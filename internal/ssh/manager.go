package ssh

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
	cryptossh "golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"github.com/ilaziness/vela/internal/system"
	"github.com/ilaziness/vela/internal/termcharset"
	"github.com/ilaziness/vela/internal/usererr"
	"github.com/ilaziness/vela/internal/utils"
	"github.com/ilaziness/vela/internal/zmodem"
)

// ErrSessionNotFound is returned when a session id is unknown or has no client.
var ErrSessionNotFound = errors.New("ssh: session not found")

// CloseReason distinguishes clean shell exits from unexpected drops.
type CloseReason string

const (
	CloseReasonClean      CloseReason = "clean"
	CloseReasonUnexpected CloseReason = "unexpected"
)

func closeReasonFromWait(err error) CloseReason {
	if err == nil {
		return CloseReasonClean
	}
	var exitErr *cryptossh.ExitError
	if errors.As(err, &exitErr) {
		return CloseReasonClean
	}
	return CloseReasonUnexpected
}

type Endpoint struct {
	Host         string
	Port         int
	User         string
	Password     string
	Key          string
	KeyPassword  string
	KeyPEM       string
	Certificate  string
	ForwardAgent bool
	StartupCmd   string
	Env          map[string]string
	Term         string // empty → xterm-256color at RequestPty
	Charset      string // utf-8 | gbk | gb18030; empty → utf-8
}

const defaultTermType = "xterm-256color"

// Wait for MOTD/prompt to finish before optional user stdin bootstrap.
const (
	shellReadyQuiet   = 300 * time.Millisecond
	shellReadyTimeout = 3 * time.Second
	shellReadyPoll    = 20 * time.Millisecond
)

func (e Endpoint) Addr() string {
	return fmt.Sprintf("%s:%d", e.Host, e.Port)
}

func (e Endpoint) ClientKey() string {
	return fmt.Sprintf("%s@%s:%d", e.User, e.Host, e.Port)
}

type HostKeyPrompt struct {
	Host           string
	Address        string
	Fingerprint    string
	KeyType        string
	Mismatch       bool
	OldFingerprint string
}

type HostKeyPrompter interface {
	Prompt(p HostKeyPrompt) error
}

type Session struct {
	ID             string
	ClientKey      string
	client         *cryptossh.Client
	session        *cryptossh.Session
	isClosed       bool
	closeMu        sync.Mutex
	OutputChan     chan []byte
	outputBuffSize int
	outputWg       sync.WaitGroup
	outputOnce     sync.Once
	Stdin          io.WriteCloser
	stopOutput     chan struct{}
	stopOutputOnce sync.Once
	manager        *Manager
	label          string
	endpoint       Endpoint
	forwardAgent   bool
	startupCmd     string
	execCmd        string // non-empty → PTY session.Start(cmd) instead of Shell()
	env            map[string]string
	term           string
	charset        string // canonical; empty/utf-8 → no codec
	inEncoder      *termcharset.Stream
	outputMu       sync.Mutex
	gotOutput      bool
	lastOutputAt   time.Time
	logMu          sync.Mutex
	logFile        *os.File
	zmFilter       *zmodem.Filter
	cwdParser      cwdParser
	cwdMu          sync.Mutex
	cwd            string
}

// ExecCommand returns the remote command for a PTY-exec session, or
// empty for a normal login shell.
func (s *Session) ExecCommand() string {
	if s == nil {
		return ""
	}
	return s.execCmd
}

type hopClient struct {
	target         *cryptossh.Client
	jumps          []*cryptossh.Client
	forwardMu      sync.Mutex
	agentForwarded bool
	agentClosers   []io.Closer
}

func (h *hopClient) Close() {
	if h == nil {
		return
	}
	// 先关 SSH，停掉 auth-agent 通道上的 ServeAgent，再关本机 Agent 连接。
	if h.target != nil {
		_ = h.target.Close()
	}
	for i := len(h.jumps) - 1; i >= 0; i-- {
		_ = h.jumps[i].Close()
	}
	h.forwardMu.Lock()
	for _, c := range h.agentClosers {
		if c != nil {
			_ = c.Close()
		}
	}
	h.agentClosers = nil
	h.agentForwarded = false
	h.forwardMu.Unlock()
}

// Options are runtime SSH client settings applied on next dial / new keepalive.
type Options struct {
	ServerAliveInterval time.Duration
	ServerAliveCountMax int
	DialTimeout         time.Duration
}

type Manager struct {
	logger                *zap.Logger
	knownHostsPath        string
	knownHostsMu          sync.Mutex
	prompter              HostKeyPrompter
	keyboardPrompter      KeyboardInteractivePrompter
	onCwd                 func(sessionID, path string)
	onSessionLogStopped   func(sessionID, reason string)
	clients               *sync.Map
	sessions              *sync.Map
	clientLocks           sync.Map
	remoteInfoCache       sync.Map
	remoteInfoFetchLocks  sync.Map
	hostMetricsCache      sync.Map
	hostMetricsFetchLocks sync.Map
	hostKey               *hostKeyStore
	keyboard              *keyboardStore
	keepAlives            sync.Map
	optsMu                sync.RWMutex
	opts                  Options
	zmodemPicker          zmodem.FilePicker
	// Per-window prompters keyed by dial context; missing keys fall back
	// to the default prompters bound to the main window.
	prompters   map[string]dialPrompters
	promptersMu sync.RWMutex
}

// dialPrompters are the prompters one window uses for its SSH dialogs.
type dialPrompters struct {
	hostKey  HostKeyPrompter
	keyboard KeyboardInteractivePrompter
}

func NewManager(logger *zap.Logger, knownHostsPath string, prompter HostKeyPrompter, keyboard KeyboardInteractivePrompter) *Manager {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &Manager{
		logger:           logger,
		knownHostsPath:   knownHostsPath,
		prompter:         prompter,
		keyboardPrompter: keyboard,
		clients:          new(sync.Map),
		sessions:         new(sync.Map),
		hostKey:          newHostKeyStore(),
		keyboard:         newKeyboardStore(),
		prompters:        make(map[string]dialPrompters),
		opts: Options{
			ServerAliveInterval: 30 * time.Second,
			DialTimeout:         30 * time.Second,
		},
	}
}

// RegisterWindowPrompters binds the prompters used by dials made with ctxKey.
func (m *Manager) RegisterWindowPrompters(ctxKey string, hostKey HostKeyPrompter, keyboard KeyboardInteractivePrompter) {
	m.promptersMu.Lock()
	m.prompters[ctxKey] = dialPrompters{hostKey: hostKey, keyboard: keyboard}
	m.promptersMu.Unlock()
}

// UnregisterWindowPrompters drops the prompters registered for ctxKey.
func (m *Manager) UnregisterWindowPrompters(ctxKey string) {
	m.promptersMu.Lock()
	delete(m.prompters, ctxKey)
	m.promptersMu.Unlock()
}

// getHostKeyPrompter returns the prompter for ctxKey, or the default one.
func (m *Manager) getHostKeyPrompter(ctxKey string) HostKeyPrompter {
	if ctxKey == "" {
		return m.prompter
	}
	m.promptersMu.RLock()
	p, ok := m.prompters[ctxKey]
	m.promptersMu.RUnlock()
	if ok {
		return p.hostKey
	}
	return m.prompter
}

// getKeyboardPrompter returns the keyboard prompter for ctxKey, or the default one.
func (m *Manager) getKeyboardPrompter(ctxKey string) KeyboardInteractivePrompter {
	if ctxKey == "" {
		return m.keyboardPrompter
	}
	m.promptersMu.RLock()
	p, ok := m.prompters[ctxKey]
	m.promptersMu.RUnlock()
	if ok {
		return p.keyboard
	}
	return m.keyboardPrompter
}

// SetZmodem enables rz/sz detection for new sessions. Nil disables.
func (m *Manager) SetZmodem(picker zmodem.FilePicker) {
	m.zmodemPicker = picker
}

func (m *Manager) SetOptions(opts Options) {
	if opts.DialTimeout <= 0 {
		opts.DialTimeout = 30 * time.Second
	}
	if opts.ServerAliveInterval < 0 {
		opts.ServerAliveInterval = 0
	}
	if opts.ServerAliveCountMax <= 0 {
		opts.ServerAliveCountMax = defaultServerAliveCountMax
	}
	m.optsMu.Lock()
	m.opts = opts
	m.optsMu.Unlock()
}

func (m *Manager) dialTimeout() time.Duration {
	m.optsMu.RLock()
	defer m.optsMu.RUnlock()
	if m.opts.DialTimeout <= 0 {
		return 30 * time.Second
	}
	return m.opts.DialTimeout
}

func (m *Manager) aliveInterval() time.Duration {
	m.optsMu.RLock()
	defer m.optsMu.RUnlock()
	return m.opts.ServerAliveInterval
}

func (m *Manager) aliveCountMax() int {
	m.optsMu.RLock()
	defer m.optsMu.RUnlock()
	if m.opts.ServerAliveCountMax <= 0 {
		return defaultServerAliveCountMax
	}
	return m.opts.ServerAliveCountMax
}

// SetOnCwd is the SFTP follow-cwd callback (OSC from PTY stdout). Must not block.
func (m *Manager) SetOnCwd(fn func(sessionID, path string)) {
	m.onCwd = fn
}

// Cwd returns the last OSC-reported interactive-shell path for SFTP follow, or "".
func (m *Manager) Cwd(sessionID string) string {
	sess, err := m.GetSession(sessionID)
	if err != nil {
		return ""
	}
	return sess.getCwd()
}

func (m *Manager) GetSession(id string) (*Session, error) {
	v, ok := m.sessions.Load(id)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrSessionNotFound, id)
	}
	return v.(*Session), nil
}

func (m *Manager) GetClient(sessionID string) (*cryptossh.Client, error) {
	sess, err := m.GetSession(sessionID)
	if err != nil {
		return nil, err
	}
	if sess.client == nil {
		return nil, fmt.Errorf("%w: %s", ErrSessionNotFound, sessionID)
	}
	return sess.client, nil
}

// Endpoint returns the dial target (host/port/user) for this session.
// Secret fields (Password, KeyPEM, ...) are populated; callers must not log them.
func (s *Session) Endpoint() Endpoint {
	return s.endpoint
}

func (m *Manager) HasSession(id string) bool {
	_, ok := m.sessions.Load(id)
	return ok
}

func (m *Manager) clientLock(key string) *sync.Mutex {
	mu, _ := m.clientLocks.LoadOrStore(key, &sync.Mutex{})
	return mu.(*sync.Mutex)
}

func hopsClientKey(hops []Endpoint, proxy ProxyConfig) string {
	if len(hops) == 0 {
		return ""
	}
	key := hops[len(hops)-1].ClientKey()
	for i := 0; i < len(hops)-1; i++ {
		key += fmt.Sprintf("via:%s@%s", hops[i].User, hops[i].Addr())
	}
	key += "|proxy:" + proxy.cacheKey()
	return key
}

// Connect dials hops and opens a session, prompting through the default
// (main window) prompters.
func (m *Manager) Connect(hops []Endpoint, proxy ProxyConfig) (string, error) {
	if len(hops) == 0 {
		return "", usererr.Coded("ssh.empty_hops", "Empty hop list")
	}
	target := hops[len(hops)-1]
	m.logger.Debug("Connecting to SSH server", zap.String("host", target.Host), zap.Int("port", target.Port))

	clientKey := hopsClientKey(hops, proxy)
	lock := m.clientLock(clientKey)
	lock.Lock()
	defer lock.Unlock()

	var client *cryptossh.Client
	if v, ok := m.clients.Load(clientKey); ok {
		m.logger.Debug("Using existing SSH client", zap.String("clientKey", clientKey))
		client = v.(*hopClient).target
	} else {
		hc, err := m.dialHops(hops, m.dialTimeout(), proxy, "")
		if err != nil {
			return "", err
		}
		m.clients.Store(clientKey, hc)
		client = hc.target
		m.startKeepAlive(clientKey, client)
		m.logger.Debug("ssh connect ok and stored in cache", zap.String("clientKey", clientKey))
	}

	sess := newSession(m, clientKey, client, target)
	m.sessions.Store(sess.ID, sess)
	return sess.ID, nil
}

// TestConnect dials hops without opening a session. ctxKey selects the
// window that owns trust / keyboard dialogs; empty uses the default prompters.
func (m *Manager) TestConnect(hops []Endpoint, proxy ProxyConfig, ctxKey string) error {
	if len(hops) == 0 {
		return usererr.Coded("ssh.empty_hops", "Empty hop list")
	}
	target := hops[len(hops)-1]
	m.logger.Debug("Testing SSH connection", zap.String("host", target.Host), zap.Int("port", target.Port))
	hc, err := m.dialHops(hops, m.dialTimeout(), proxy, ctxKey)
	if err != nil {
		return err
	}
	defer hc.Close()
	m.logger.Debug("Test SSH connect successful", zap.String("host", target.Host), zap.Int("port", target.Port))
	return nil
}

func (m *Manager) Start(id string, cols, rows int) error {
	m.logger.Debug("Starting SSH connection", zap.String("id", id))
	sess, err := m.GetSession(id)
	if err != nil {
		return err
	}
	return sess.Start(cols, rows)
}

func (m *Manager) Resize(id string, cols, rows int) error {
	sess, err := m.GetSession(id)
	if err != nil {
		return err
	}
	return sess.Resize(cols, rows)
}

func (m *Manager) CloseAll() {
	m.logger.Debug("Close ssh all")
	m.sessions.Range(func(_, value any) bool {
		_ = value.(*Session).closePTY()
		return true
	})
	m.clients.Range(func(key, value any) bool {
		ck := key.(string)
		m.stopKeepAlive(ck)
		value.(*hopClient).Close()
		m.clients.Delete(ck)
		m.clearHostMetrics(ck)
		return true
	})
	m.sessions = new(sync.Map)
}

func (m *Manager) CloseSession(id string) error {
	m.logger.Debug("CloseByID", zap.String("ID", id))
	sess, err := m.GetSession(id)
	if err != nil {
		return err
	}
	clientKey := sess.ClientKey
	_ = sess.closePTY()
	m.sessions.Delete(id)
	m.closeClientIfNoConnections(clientKey)
	return nil
}

func (m *Manager) closeClientIfNoConnections(clientKey string) {
	lock := m.clientLock(clientKey)
	lock.Lock()
	defer lock.Unlock()
	hasOther := false
	m.sessions.Range(func(_, value any) bool {
		if value.(*Session).ClientKey == clientKey {
			hasOther = true
			return false
		}
		return true
	})
	m.logger.Debug("closeClientIfNoConnections", zap.String("clientKey", clientKey), zap.Bool("hasOtherConnections", hasOther))
	if hasOther {
		return
	}
	m.stopKeepAlive(clientKey)
	if client, ok := m.clients.LoadAndDelete(clientKey); ok {
		client.(*hopClient).Close()
	}
	m.clearHostMetrics(clientKey)
}

func (m *Manager) SetHostKeyDecision(host string, accept bool) error {
	return m.hostKey.decide(host, accept)
}

func newSession(m *Manager, clientKey string, client *cryptossh.Client, target Endpoint) *Session {
	sc := &Session{
		manager:        m,
		ClientKey:      clientKey,
		client:         client,
		ID:             utils.GenerateRandomID(),
		OutputChan:     make(chan []byte, 200),
		stopOutput:     make(chan struct{}),
		outputBuffSize: 1024 * 10,
		label:          sessionLabel(target),
		endpoint:       target,
		forwardAgent:   target.ForwardAgent,
		startupCmd:     target.StartupCmd,
		env:            target.Env,
		term:           target.Term,
	}
	charset, err := termcharset.Normalize(target.Charset)
	if err != nil {
		charset = termcharset.UTF8
	}
	sc.charset = charset
	// One encoder for Stdin (WriteCloser serializes concurrent writers).
	// Decoders are created per PTY pipe — stdout/stderr must not share Stream state.
	if enc, err := termcharset.NewEncoder(charset); err == nil {
		sc.inEncoder = enc
	} else {
		m.logger.Warn("terminal charset encoder", zap.String("charset", charset), zap.Error(err))
	}
	if m.zmodemPicker != nil {
		sc.zmFilter = zmodem.NewFilter(sc.ID, zmodem.Deps{
			Picker:   m.zmodemPicker,
			Logger:   m.logger,
			Annotate: sc.annotateOutput,
		})
	}
	return sc
}

// annotateOutput injects local terminal text (Zmodem progress). Non-blocking.
func (sc *Session) annotateOutput(data []byte) {
	if len(data) == 0 {
		return
	}
	sc.teeOutput(data)
	select {
	case sc.OutputChan <- data:
	case <-sc.stopOutput:
	default:
		sc.manager.logger.Debug("annotateOutput dropped: output buffer full", zap.String("id", sc.ID))
	}
}

func (sc *Session) Start(cols, rows int) error {
	sc.manager.logger.Debug("Starting SSH session", zap.String("id", sc.ID), zap.String("size", fmt.Sprintf("%dx%d", cols, rows)))
	if sc.forwardAgent {
		if err := sc.manager.enableAgentForward(sc.ClientKey); err != nil {
			sc.manager.logger.Error("SSH agent forwarding enable failed", zap.Error(err), zap.String("id", sc.ID))
			return usererr.Wrap(err, "ssh.agent_forward_failed", "SSH agent forwarding failed: %s")
		}
	}
	var err error
	sc.session, err = sc.client.NewSession()
	if err != nil {
		return usererr.Wrap(err, "ssh.start_session_failed", "Failed to start session: %s")
	}
	if sc.forwardAgent {
		if err = agent.RequestAgentForwarding(sc.session); err != nil {
			sc.manager.logger.Error("SSH agent forwarding request denied", zap.Error(err), zap.String("id", sc.ID))
			return sc.failStart(usererr.Wrap(err, "ssh.agent_forward_denied", "SSH agent forwarding was denied: %s"))
		}
	}
	term := sc.term
	if term == "" {
		term = defaultTermType
	}
	if err = sc.session.RequestPty(term, rows, cols, cryptossh.TerminalModes{
		cryptossh.ECHO:          1,
		cryptossh.TTY_OP_ISPEED: 14400,
		cryptossh.TTY_OP_OSPEED: 14400,
	}); err != nil {
		return sc.failStart(err)
	}
	// Best-effort Setenv (often rejected without AcceptEnv). Env is also
	// applied via stdin after the shell prompt is ready.
	for k, v := range filterEnv(sc.env) {
		if setErr := sc.session.Setenv(k, v); setErr != nil {
			sc.manager.logger.Debug("SSH Setenv skipped",
				zap.String("id", sc.ID), zap.String("key", k), zap.Error(setErr))
		}
	}
	if err = sc.startInput(); err != nil {
		return sc.failStart(err)
	}
	if err = sc.startOutput(); err != nil {
		return sc.failStart(err)
	}
	if sc.execCmd != "" {
		// PTY exec (docker exec / logs -f): no login shell, no stdin bootstrap.
		if err = sc.session.Start(sc.execCmd); err != nil {
			return sc.failStart(err)
		}
	} else {
		// Login shell (not exec): sshd prints MOTD / Last login. SFTP cwd is OSC-only
		// from PTY stdout (feedCwd). Do not session.Start-wrap or type into stdin to
		// force reports — that drops the banner or echoes into HISTFILE.
		if err = sc.session.Shell(); err != nil {
			return sc.failStart(err)
		}
		userBoot := buildStdinBootstrap(sc.env, sc.startupCmd)
		if userBoot != "" {
			stdin := sc.Stdin
			id := sc.ID
			logger := sc.manager.logger
			system.SafeGo(func() {
				sc.waitShellReady(shellReadyTimeout)
				sc.closeMu.Lock()
				closed := sc.isClosed
				sc.closeMu.Unlock()
				if closed || stdin == nil {
					return
				}
				if writeErr := writeStdinLine(stdin, userBoot); writeErr != nil {
					logger.Warn("session stdin bootstrap failed",
						zap.String("id", id), zap.Error(writeErr))
				}
			})
		}
	}
	pty := sc.session
	go func() {
		waitErr := pty.Wait()
		sc.closeMu.Lock()
		alreadyClosed := sc.isClosed
		sc.closeMu.Unlock()
		// CloseByID/closePTY already ran — do not emit a second close notification.
		if alreadyClosed {
			return
		}
		reason := closeReasonFromWait(waitErr)
		if waitErr != nil {
			sc.manager.logger.Debug("SSH session ended with error:",
				zap.String("msg", waitErr.Error()),
				zap.String("id", sc.ID),
				zap.String("reason", string(reason)),
			)
		} else {
			sc.manager.logger.Debug("SSH session ended",
				zap.String("ID", sc.ID),
				zap.String("reason", string(reason)),
			)
		}
		_ = sc.manager.CloseSession(sc.ID)
	}()
	return nil
}

func (sc *Session) failStart(err error) error {
	if sc.Stdin != nil {
		_ = sc.Stdin.Close()
		sc.Stdin = nil
	}
	if sc.session != nil {
		_ = sc.session.Close()
		sc.session = nil
	}
	return err
}

func (sc *Session) startOutput() error {
	stdout, err := sc.session.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := sc.session.StderrPipe()
	if err != nil {
		return err
	}
	sc.outputWg.Go(sc.readFromPipe(stdout, "stdout"))
	sc.outputWg.Go(sc.readFromPipe(stderr, "stderr"))
	return nil
}

func (sc *Session) readFromPipe(pipe io.Reader, pipeName string) func() {
	return func() {
		defer system.RecoverFromPanic()
		decoder, err := termcharset.NewDecoder(sc.charset)
		if err != nil {
			sc.manager.logger.Warn("terminal charset decoder",
				zap.String("id", sc.ID), zap.String("pipe", pipeName),
				zap.String("charset", sc.charset), zap.Error(err))
		}
		buf := make([]byte, sc.outputBuffSize)
		emit := func(data []byte) bool {
			if len(data) == 0 {
				return true
			}
			sc.teeOutput(data)
			select {
			case sc.OutputChan <- data:
				return true
			case <-sc.stopOutput:
				return false
			}
		}
		// Zmodem is a PTY/stdout protocol; do not feed stderr into the shared filter.
		useZm := sc.zmFilter != nil && pipeName == "stdout"
		for {
			n, err := pipe.Read(buf)
			if n > 0 {
				sc.noteOutput()
				data := make([]byte, n)
				copy(data, buf[:n])
				if useZm {
					data = sc.zmFilter.FeedOut(data)
				}
				if decoder != nil && len(data) > 0 {
					data = decoder.Bytes(data)
				}
				if pipeName == "stdout" && len(data) > 0 {
					sc.feedCwd(data) // SFTP follow-cwd OSC ingest
				}
				if !emit(data) {
					return
				}
			}
			if err != nil {
				if errors.Is(err, io.EOF) {
					if decoder != nil {
						_ = emit(decoder.Flush())
					}
					sc.manager.logger.Debug(fmt.Sprintf("%s EOF reached", pipeName), zap.String("id", sc.ID))
					return
				}
				sc.manager.logger.Error(fmt.Sprintf("Error reading from %s:", pipeName), zap.Error(err), zap.String("id", sc.ID))
				return
			}
		}
	}
}

func (sc *Session) closeOutputChan() {
	sc.outputOnce.Do(func() {
		close(sc.OutputChan)
	})
}

func (sc *Session) startInput() error {
	stdin, err := sc.session.StdinPipe()
	if err != nil {
		return err
	}
	if sc.zmFilter != nil {
		sc.zmFilter.BindStdin(stdin)
		stdin = sc.zmFilter.WrapStdin()
	}
	// Encoder outside Zmodem wrap: user keystrokes / SendToSession encode;
	// Zmodem protocol never enters WrapStdin from WS during transfer.
	sc.Stdin = termcharset.WrapWriteCloser(stdin, sc.inEncoder)
	return nil
}

func (sc *Session) closePTY() error {
	sc.closeMu.Lock()
	sc.manager.logger.Debug("Closing SSH connection", zap.String("ID", sc.ID))
	if sc.isClosed {
		sc.closeMu.Unlock()
		return nil
	}
	sc.isClosed = true
	if sc.zmFilter != nil {
		sc.zmFilter.Reset()
	}
	// Flush charset encoder (held incomplete UTF-8) before tearing down the PTY.
	if sc.Stdin != nil {
		_ = sc.Stdin.Close()
		sc.Stdin = nil
	}
	// Close log under locks; emit after unlock so callbacks cannot deadlock on closeMu.
	sc.logMu.Lock()
	logID, logStopped := sc.closeLogFileLocked()
	sc.logMu.Unlock()
	sc.stopOutputOnce.Do(func() { close(sc.stopOutput) })
	if sc.session != nil {
		_ = sc.session.Signal(cryptossh.SIGTERM)
		_ = sc.session.Close()
		sc.session = nil
	}
	sc.closeMu.Unlock()
	if logStopped {
		sc.emitLogStopped(logID, SessionLogStopReasonClosed)
	}
	go func() {
		sc.outputWg.Wait()
		sc.closeOutputChan()
		sc.manager.logger.Debug("Output channel closed in Close()", zap.String("ID", sc.ID))
	}()
	return nil
}

func (sc *Session) Resize(cols, rows int) error {
	sc.manager.logger.Debug("Resizing SSH session", zap.String("id", sc.ID), zap.Int("cols", cols), zap.Int("rows", rows))
	sc.closeMu.Lock()
	closed := sc.isClosed
	sess := sc.session
	sc.closeMu.Unlock()
	if closed || sess == nil {
		// Exec sessions keep the Term after the remote process exits;
		// window resizes against a dead channel are ignored.
		return nil
	}
	return sess.WindowChange(rows, cols)
}

func (sc *Session) noteOutput() {
	sc.outputMu.Lock()
	sc.gotOutput = true
	sc.lastOutputAt = time.Now()
	sc.outputMu.Unlock()
}

// waitShellReady waits until remote output has gone quiet after the first
// chunk (MOTD/prompt), or until timeout — then stdin injection is safer.
func (sc *Session) waitShellReady(timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		sc.closeMu.Lock()
		closed := sc.isClosed
		sc.closeMu.Unlock()
		if closed {
			return
		}
		sc.outputMu.Lock()
		got := sc.gotOutput
		last := sc.lastOutputAt
		sc.outputMu.Unlock()
		if got && time.Since(last) >= shellReadyQuiet {
			return
		}
		time.Sleep(shellReadyPoll)
	}
}

// filterEnv drops empty keys and TERM (PTY term owns TERM).
func filterEnv(env map[string]string) map[string]string {
	if len(env) == 0 {
		return nil
	}
	out := make(map[string]string, len(env))
	for k, v := range env {
		k = strings.TrimSpace(k)
		if k == "" || strings.EqualFold(k, "TERM") {
			continue
		}
		out[k] = v
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// buildStdinBootstrap builds one shell line: exports + optional startup command.
// Empty when neither is configured. Visible to the user (not echo-suppressed).
func buildStdinBootstrap(env map[string]string, startup string) string {
	env = filterEnv(env)
	startup = strings.TrimSpace(startup)
	if len(env) == 0 && startup == "" {
		return ""
	}
	var parts []string
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		parts = append(parts, "export "+bashSingleQuote(k)+"="+bashSingleQuote(env[k]))
	}
	if startup != "" {
		parts = append(parts, startup)
	}
	return strings.Join(parts, "; ")
}

func bashSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func writeStdinLine(stdin io.Writer, line string) error {
	if stdin == nil {
		return usererr.Coded("ssh.stdin_unavailable", "Standard input is not available")
	}
	_, err := io.WriteString(stdin, line+"\n")
	return err
}
