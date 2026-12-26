package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"uuid"

	genkitAI "github.com/firebase/genkit/go/ai"
	"go.uber.org/zap"

	"github.com/ilaziness/vela/internal/ai"
	"github.com/ilaziness/vela/internal/ai/tool"
	"github.com/ilaziness/vela/internal/bookmark"
	"github.com/ilaziness/vela/internal/config"
	"github.com/ilaziness/vela/internal/database"
	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/internal/mcpserver"
	"github.com/ilaziness/vela/internal/secret"
	"github.com/ilaziness/vela/internal/serial"
	"github.com/ilaziness/vela/internal/ssh"
	"github.com/ilaziness/vela/internal/sshkey"
	"github.com/ilaziness/vela/internal/termio"
	"github.com/ilaziness/vela/internal/usererr"
)

const EventAIStreamChunk = "eventAIStreamChunk"

// AIStreamChunkData is the event payload for agent streaming.
type AIStreamChunkData struct {
	SessionID  string `json:"sessionId"`
	Type       string `json:"type"`
	ID         string `json:"id,omitempty"`
	Delta      string `json:"delta,omitempty"`
	Title      string `json:"title,omitempty"` // EventSessionTitle only
	ToolCallID string `json:"toolCallId,omitempty"`
	ToolName   string `json:"toolName,omitempty"`
	ApprovalID string `json:"approvalId,omitempty"`
	Input      any    `json:"input,omitempty"`
	Output     any    `json:"output,omitempty"`
	ErrorText  string `json:"errorText,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

var ErrAINotEnabled = usererr.Coded("ai.not_enabled", "AI assistant is not enabled. Open Settings → AI assistant to configure and enable it.")
var ErrGenerationStopped = errors.New("generation stopped")

type AIMessage struct {
	ID        string `json:"id"`
	SessionID string `json:"session_id"`
	Role      string `json:"role"`
	Content   string `json:"content"`
	Parts     string `json:"parts"`
	Status    string `json:"status"` // "" | cancelled | denied
	RunID     string `json:"run_id,omitempty"`
	Timestamp int64  `json:"timestamp"`
}

type AISession struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
}

type SSHContext struct {
	LinkID string `json:"link_id,omitempty"`
	Host   string `json:"host"`
	Port   int    `json:"port"`
	User   string `json:"user"`
}

// ChatAttachment is one file from the composer.
// Picker/drop files send Path only; pasted images send DataURL and are copied locally.
type ChatAttachment struct {
	DataURL  string `json:"data_url,omitempty"`
	Path     string `json:"path,omitempty"`
	Filename string `json:"filename,omitempty"`
	MIME     string `json:"mime,omitempty"`
}

type ChatRequest struct {
	SessionID   string           `json:"session_id"`
	RunID       string           `json:"run_id,omitempty"`
	NewMessage  string           `json:"new_message"`
	Attachments []ChatAttachment `json:"attachments,omitempty"`
	SSHContext  *SSHContext      `json:"ssh_context,omitempty"`
	// Mode is "ask" or "agent" for this turn. Empty or unknown means ask.
	Mode string `json:"mode,omitempty"`
	// ProviderID selects which configured AI provider to use. Empty falls back to default.
	ProviderID string `json:"provider_id,omitempty"`
}

type ChatResponse struct {
	Message AIMessage `json:"message"`
}

type ToolApprovalRequest struct {
	SessionID  string `json:"session_id"`
	ApprovalID string `json:"approval_id"`
	Approved   bool   `json:"approved"`
	Reason     string `json:"reason,omitempty"`
	// Terminal marks approval whose command runs inside the bound terminal
	// (PTY input) instead of the exec channel; echo annotations are skipped.
	Terminal   bool        `json:"terminal,omitempty"`
	SSHContext *SSHContext `json:"ssh_context,omitempty"`
	// Mode is the UI mode at approval time. Live runs ignore it (tools were
	// fixed at send). Cold resume uses this value; turn mode is not yet
	// persisted, so UI keeps Agent-only approve gated while Ask is on.
	// Empty or unknown means ask.
	Mode string `json:"mode,omitempty"`
}

type approvalDecision struct {
	Approved bool
	Reason   string
	Terminal bool
}

type agentRun struct {
	runID       string
	cancel      context.CancelFunc
	approvals   map[string]chan approvalDecision
	persister   *turnPersister
	execCancel  context.CancelFunc // cancels the in-flight run_ssh_command Exec only
	execPending bool               // approved, Exec not registered yet (approve→Exec race)
	execAbort   bool               // CancelSSHExec while execPending
	userStopped bool               // user hit stop; soft-deny pending tools, mark turn cancelled
	mu          sync.Mutex
}

type Service struct {
	logger      *zap.Logger
	store       *config.Store
	sshMgr      *ssh.Manager
	serialMgr   *serial.Manager
	hub         *termio.Hub
	vault       *secret.Vault
	emit        func(AIStreamChunkData)
	engine      *ai.AIEngine
	sessionRepo database.AISessionRepository
	// screenFn reads the bound terminal's screen text (UI-provided); nil
	// disables the read_terminal tool.
	screenFn func(linkID string, scrollbackLines int) (string, error)
	// bookmarks / keys / globalProxyFn back the built-in MCP server tools.
	bookmarks     *bookmark.Service
	keys          *sshkey.Service
	globalProxyFn func() ssh.GlobalProxy

	engineMu        sync.Mutex
	activeEngineKey string
	runsMu          sync.Mutex
	runs            map[string]*agentRun
	// cancelled records run IDs cancelled via CancelChat before (or while) Chat registers.
	cancelled map[string]struct{}
	// coldApprovals accumulates decisions when no live Chat is waiting (reload).
	coldApprovals map[string]map[string]approvalDecision
	// mcpSrv is the built-in MCP server runtime (lazy).
	mcpSrv   *mcpserver.Server
	mcpSrvMu sync.Mutex
	// mcpOpMu serializes lifecycle operations so the saved enabled flag and
	// runtime listener cannot diverge under concurrent settings saves/toggles.
	mcpOpMu sync.Mutex
	// mcpListeners are UI refreshers notified after any MCP state change.
	mcpListenerMu  sync.Mutex
	mcpListenerSeq uint64
	mcpListeners   map[uint64]func()
}

// Deps wires the agent service to app engines. Emit receives every stream
// chunk tagged with its AI session id; it runs on the Run goroutine.
type Deps struct {
	Logger      *zap.Logger
	Store       *config.Store
	SSH         *ssh.Manager
	Serial      *serial.Manager
	Hub         *termio.Hub
	Vault       *secret.Vault
	Emit        func(AIStreamChunkData)
	SessionRepo database.AISessionRepository
	// Screen reads a bound session's terminal screen text; nil disables
	// the read_terminal tool.
	Screen func(linkID string, scrollbackLines int) (string, error)
	// Bookmarks / Keys / GlobalProxy back the built-in MCP server tools.
	Bookmarks   *bookmark.Service
	Keys        *sshkey.Service
	GlobalProxy func() ssh.GlobalProxy
}

func New(d Deps) *Service {
	// Do not decrypt API keys or init Genkit here: the vault may be locked
	// and engine init would block startup.
	return &Service{
		logger: d.Logger, store: d.Store, sshMgr: d.SSH, serialMgr: d.Serial,
		hub: d.Hub, vault: d.Vault, emit: d.Emit, sessionRepo: d.SessionRepo,
		screenFn:      d.Screen,
		bookmarks:     d.Bookmarks,
		keys:          d.Keys,
		globalProxyFn: d.GlobalProxy,
		runs:          make(map[string]*agentRun),
		cancelled:     make(map[string]struct{}),
		coldApprovals: make(map[string]map[string]approvalDecision),
	}
}
func (s *Service) GetConfig() (*AIConfig, error) {
	if s.store == nil {
		return nil, usererr.Coded("ai.config_unavailable", "Config service is not initialized")
	}
	cfg := s.store.Config.AI
	return &cfg, nil
}

func (s *Service) selectedProviderID(requested string) string {
	if id := strings.TrimSpace(requested); id != "" {
		return id
	}
	if s.store != nil {
		return s.store.AgentProviderID()
	}
	return ""
}

func engineFingerprint(cfg *AIConfig, p ai.ProviderConfig) string {
	return fmt.Sprintf("%s|%s|%s|%s|%s|%g|%d|%t|%d",
		p.ID, p.Provider, p.Model, p.Endpoint, p.APIKeyEncrypted,
		cfg.Temperature, cfg.MaxTokens, cfg.EchoSSHCommands, cfg.MaxAgentTurns,
	)
}

func (s *Service) engineConfig(cfg *AIConfig, providerID string) (*ai.Config, ai.ProviderConfig, string, error) {
	p, ok := cfg.ResolveProvider(providerID)
	if !ok {
		return nil, ai.ProviderConfig{}, "", usererr.Coded("ai.provider_not_configured", "No AI provider configured")
	}
	key := engineFingerprint(cfg, p)
	if !p.Provider.NeedsAPIKey() {
		p.APIKey = ""
		return cfg, p, key, nil
	}
	apiKey := p.APIKey
	if apiKey == "" && p.APIKeyEncrypted != "" {
		decrypted, err := s.decryptAPIKey(p.APIKeyEncrypted)
		if err != nil {
			return nil, ai.ProviderConfig{}, "", err
		}
		apiKey = decrypted
	}
	p.APIKey = apiKey
	return cfg, p, key, nil
}

func (s *Service) engineReadyFor(key string) bool {
	s.engineMu.Lock()
	defer s.engineMu.Unlock()
	return s.engine != nil && s.engine.IsEnabled() && s.activeEngineKey == key
}

func (s *Service) ensureEngine(cfg *AIConfig, providerID string) error {
	if cfg == nil || !cfg.Enabled {
		return ErrAINotEnabled
	}
	pid := s.selectedProviderID(providerID)
	p, ok := cfg.ResolveProvider(pid)
	if ok && s.engineReadyFor(engineFingerprint(cfg, p)) {
		return nil
	}
	return s.reloadEngine(cfg, pid)
}

func (s *Service) reloadEngine(cfg *AIConfig, providerID string) error {
	if cfg == nil || !cfg.Enabled {
		s.engineMu.Lock()
		defer s.engineMu.Unlock()
		s.activeEngineKey = ""
		if s.engine != nil {
			// Keep filesystem/web-search/etc. so catalog publish on disable stays accurate.
			disabled := ai.Config{Enabled: false}
			if cfg != nil {
				disabled = *cfg
				disabled.Enabled = false
				disabled.APIKey = ""
			}
			_ = s.engine.SetConfig(&disabled)
		}
		return nil
	}
	engineCfg, providerCfg, key, err := s.engineConfig(cfg, s.selectedProviderID(providerID))
	if err != nil {
		return err
	}
	s.engineMu.Lock()
	defer s.engineMu.Unlock()
	if s.engine == nil {
		s.engine = ai.NewAIEngine(s.logger)
	}
	s.engine.SetUserDataDir(s.userDataDir())
	if err := s.engine.SetConfigWithProvider(engineCfg, providerCfg); err != nil {
		s.activeEngineKey = ""
		return usererr.Wrap(err, "ai.engine_config_failed", "Failed to apply AI engine settings: %s")
	}
	s.activeEngineKey = key
	return nil
}

// Reload re-reads the AI config from the store and hot-swaps the engine.
// Used when settings persist config through their own path.
func (s *Service) Reload() error {
	cfg, err := s.GetConfig()
	if err != nil {
		return err
	}
	err = s.reloadEngine(cfg, "")
	s.SyncMCPServer()
	return err
}

func (s *Service) SaveConfig(cfg AIConfig) error {
	return s.saveConfig(cfg, false)
}

func (s *Service) saveConfig(cfg AIConfig, reset bool) error {
	cfg.Normalize()
	runtimeKeys := make(map[string]string, len(cfg.Providers))
	for i := range cfg.Providers {
		p := &cfg.Providers[i]
		if p.APIKey != "" {
			runtimeKeys[p.ID] = p.APIKey
			encrypted, err := s.encryptAPIKey(p.APIKey)
			if err != nil {
				return usererr.Wrap(err, "ai.encrypt_key_failed", "Failed to encrypt API key: %s")
			}
			p.APIKeyEncrypted = encrypted
			p.APIKey = ""
		}
	}
	if cfg.WebSearch.APIKey != "" {
		encrypted, err := s.encryptAPIKey(cfg.WebSearch.APIKey)
		if err != nil {
			return usererr.Wrap(err, "ai.encrypt_search_key_failed", "Failed to encrypt web search API key: %s")
		}
		cfg.WebSearch.APIKeyEncrypted = encrypted
		cfg.WebSearch.APIKey = ""
	}
	// MCP access key is a bearer token: persist only its SHA-256 hash.
	if strings.TrimSpace(cfg.MCPServer.AccessKey) != "" {
		cfg.MCPServer.AccessKeyHash = mcpserver.HashAccessKey(cfg.MCPServer.AccessKey)
	}
	cfg.MCPServer.AccessKey = ""
	if !reset {
		prev, prevErr := s.GetConfig()
		if prevErr == nil && prev != nil {
			prevEncByID := make(map[string]string, len(prev.Providers))
			for _, pp := range prev.Providers {
				prevEncByID[pp.ID] = pp.APIKeyEncrypted
			}
			for i := range cfg.Providers {
				p := &cfg.Providers[i]
				if p.APIKey == "" && p.APIKeyEncrypted == "" {
					p.APIKeyEncrypted = prevEncByID[p.ID]
				}
			}
		}
		// Search keys are provider-scoped: never reuse another vendor's ciphertext.
		if cfg.WebSearch.APIKey == "" && cfg.WebSearch.APIKeyEncrypted == "" &&
			prevErr == nil && prev != nil &&
			cfg.WebSearch.Provider == prev.WebSearch.Provider &&
			tool.ValidSearchProvider(cfg.WebSearch.Provider) {
			cfg.WebSearch.APIKeyEncrypted = prev.WebSearch.APIKeyEncrypted
		}
		if cfg.MCPServer.AccessKeyHash == "" && prevErr == nil && prev != nil {
			cfg.MCPServer.AccessKeyHash = prev.MCPServer.AccessKeyHash
		}
	}
	cfg.MCPServer.Normalize()

	// Unconfigured provider must not keep a usable encrypted key on disk.
	if !tool.ValidSearchProvider(cfg.WebSearch.Provider) {
		cfg.WebSearch.Provider = ""
		cfg.WebSearch.APIKey = ""
		cfg.WebSearch.APIKeyEncrypted = ""
	}

	cfg.Filesystem.AllowedDirs = tool.SanitizeAllowedDirs(cfg.Filesystem.AllowedDirs)

	if err := s.saveAI(cfg); err != nil {
		return err
	}
	for i := range cfg.Providers {
		if rk, ok := runtimeKeys[cfg.Providers[i].ID]; ok {
			cfg.Providers[i].APIKey = rk
		}
	}
	// Web search keys stay on the Chat RunDeps path only — not in Genkit engine config.
	err := s.reloadEngine(&cfg, "")
	s.SyncMCPServer()
	return err
}

func (s *Service) ResetConfig() error {
	return s.saveConfig(AIConfig{
		Enabled:         false,
		Temperature:     0,
		MaxTokens:       2048,
		EchoSSHCommands: false,
		MaxAgentTurns:   ai.DefaultMaxAgentTurns,
		Filesystem:      ai.FileSystemConfig{AllowedDirs: nil},
		WebSearch:       ai.WebSearchConfig{},
	}, true)
}

// ResetToolsConfig clears filesystem allowlist and web search settings only.
func (s *Service) ResetToolsConfig() error {
	cfg, err := s.GetConfig()
	if err != nil {
		return err
	}
	if cfg == nil {
		return nil
	}
	out := *cfg
	out.APIKey = ""
	out.Filesystem = ai.FileSystemConfig{}
	out.WebSearch = ai.WebSearchConfig{}
	// reset=true skips key-preserve so cleared WebSearch stays empty; LLM ciphertext
	// remains on out from GetConfig.
	return s.saveConfig(out, true)
}

func (s *Service) GetProviders() []ai.ProviderInfo { return ai.GetAllProviders() }

func (s *Service) GetWebSearchProviders() []tool.SearchProviderInfo {
	return tool.GetAllSearchProviders()
}

// ValidateAllowedDir checks that path is an existing local directory and returns its absolute form.
func (s *Service) ValidateAllowedDir(path string) (string, error) {
	return tool.ValidateAllowedDir(path)
}

// SetFilesystemAllowedDirs persists the FS allowlist without reloading the Genkit engine.
func (s *Service) SetFilesystemAllowedDirs(dirs []string) error {
	cfg, err := s.GetConfig()
	if err != nil {
		return err
	}
	if cfg == nil {
		return usererr.Coded("ai.config_nil", "AI config is missing")
	}
	out := *cfg
	out.Filesystem.AllowedDirs = tool.SanitizeAllowedDirs(dirs)
	if err := s.saveAI(out); err != nil {
		return err
	}
	engine, _, err := s.ensureEngineDir()
	if err != nil {
		return err
	}
	engine.PublishBuiltinFromConfig(&out)
	return nil
}

func (s *Service) resolveWebSearchRuntime(cfg *AIConfig) (tool.WebSearchRuntime, error) {
	if cfg == nil || !tool.ValidSearchProvider(cfg.WebSearch.Provider) {
		return tool.WebSearchRuntime{}, nil
	}
	key := strings.TrimSpace(cfg.WebSearch.APIKey)
	if key == "" && cfg.WebSearch.APIKeyEncrypted != "" {
		decrypted, err := s.decryptAPIKey(cfg.WebSearch.APIKeyEncrypted)
		if err != nil {
			return tool.WebSearchRuntime{}, err
		}
		key = decrypted
	}
	if key == "" {
		return tool.WebSearchRuntime{}, nil
	}
	return tool.WebSearchRuntime{
		Provider: cfg.WebSearch.Provider,
		APIKey:   key,
	}, nil
}

// NewSessionTitleID is the stable persisted title for an empty AI session.
// UI displays via i18n key ai.session.new.
const NewSessionTitleID = "__new_session__"

func isNewSessionTitle(title string) bool {
	t := strings.TrimSpace(title)
	return t == "" || t == NewSessionTitleID
}

const (
	truncatedSessionTitleRunes = 20
	sessionTitleRefineTimeout  = 12 * time.Second
)

// truncateSessionTitle is the immediate placeholder title from the first user message.
func truncateSessionTitle(msg string) string {
	runes := []rune(strings.TrimSpace(msg))
	if len(runes) == 0 {
		return NewSessionTitleID
	}
	if len(runes) > truncatedSessionTitleRunes {
		runes = runes[:truncatedSessionTitleRunes]
	}
	return string(runes)
}

func (s *Service) CreateSession() (*AISession, error) {
	session := &database.AISession{Title: NewSessionTitleID}
	if err := s.sessionRepo.CreateSession(context.Background(), session); err != nil {
		return nil, err
	}
	return toAISession(session), nil
}
func (s *Service) GetSession(id string) (*AISession, error) {
	session, err := s.sessionRepo.GetSession(context.Background(), id)
	if err != nil {
		return nil, mapSessionNotFound(err)
	}
	return toAISession(session), nil
}

// mapSessionNotFound converts a repository miss into the user-facing error
// code; other errors pass through unchanged.
func mapSessionNotFound(err error) error {
	if database.IsNotFound(err) {
		return usererr.Coded("session.not_found", "Session not found")
	}
	return err
}
func (s *Service) ListSessions(limit int) ([]*AISession, error) {
	sessions, err := s.sessionRepo.ListSessions(context.Background(), limit)
	if err != nil {
		return nil, err
	}
	out := make([]*AISession, len(sessions))
	for i, sess := range sessions {
		out[i] = toAISession(sess)
	}
	return out, nil
}
func (s *Service) DeleteSession(id string) error {
	_ = s.StopGeneration(id)
	err := mapSessionNotFound(s.sessionRepo.DeleteSession(context.Background(), id))
	if dir := s.userDataDir(); dir != "" {
		if rmErr := ai.RemoveSessionAttachments(dir, id); rmErr != nil {
			s.logger.Error("remove session attachments",
				zap.String("sessionId", id),
				zap.Error(rmErr),
			)
		}
	}
	return err
}
func (s *Service) ListMessages(sessionID string) ([]*AIMessage, error) {
	messages, err := s.sessionRepo.ListMessages(context.Background(), sessionID)
	if err != nil {
		return nil, err
	}
	out := make([]*AIMessage, len(messages))
	for i, m := range messages {
		out[i] = toAIMessage(m)
	}
	return out, nil
}

// listSealedChatMessages is Genkit replay history: skip in-flight run_id rows.
func (s *Service) listSealedChatMessages(sessionID string) ([]ai.ChatMessage, error) {
	history, err := s.sessionRepo.ListMessages(context.Background(), sessionID)
	if err != nil {
		return nil, err
	}
	messages := make([]ai.ChatMessage, 0, len(history))
	for _, msg := range history {
		if msg.RunID != "" {
			continue
		}
		messages = append(messages, ai.ChatMessage{Role: msg.Role, Content: msg.Content, Parts: msg.Parts})
	}
	return messages, nil
}

func (s *Service) UpdateSession(session *AISession) error {
	err := s.sessionRepo.UpdateSession(context.Background(), &database.AISession{
		ID: session.ID, Title: session.Title,
		CreatedAt: time.Unix(session.CreatedAt, 0), UpdatedAt: time.Unix(session.UpdatedAt, 0),
	})
	return mapSessionNotFound(err)
}

func (s *Service) Chat(req *ChatRequest) (*ChatResponse, error) {
	if req == nil {
		return nil, usererr.Coded("ai.chat_request_nil", "Chat request is missing")
	}
	sessionID := strings.TrimSpace(req.SessionID)
	newMessage := strings.TrimSpace(req.NewMessage)
	runID := strings.TrimSpace(req.RunID)
	if sessionID == "" || newMessage == "" {
		return nil, usererr.Coded("ai.session_message_required", "Session and message are required")
	}
	if runID == "" {
		runID = uuid.New().String()
	}
	// Clear pre-register cancel marks even when Chat fails before run registration.
	defer s.clearCancelledRun(runID)

	// Seal crash leftovers so a pending interrupt is visible. Does not stop a live run.
	s.sealOrphanRuns(sessionID)

	messages, err := s.listSealedChatMessages(sessionID)
	if err != nil {
		return nil, err
	}
	if ai.TurnHasInterrupt(messages) {
		return nil, usererr.Coded("ai.approval_pending", "Resolve the pending tool approval before sending a new message")
	}

	userParts := []*genkitAI.Part{genkitAI.NewTextPart(newMessage)}
	var attachErr error
	dataDir, err := s.requireUserDataDir()
	if err != nil {
		attachErr = err
	} else {
		attInputs := make([]ai.ChatAttachmentInput, len(req.Attachments))
		for i, a := range req.Attachments {
			attInputs[i] = ai.ChatAttachmentInput{
				DataURL:  a.DataURL,
				Path:     a.Path,
				Filename: a.Filename,
				MIME:     a.MIME,
			}
		}
		parts, perr := ai.PersistUserAttachments(dataDir, sessionID, newMessage, attInputs, func() string {
			return uuid.New().String()
		})
		if perr != nil {
			attachErr = perr
		} else {
			userParts = parts
		}
	}
	firstTurn := len(messages) == 0
	userMsg, err := s.insertUserChatMessage(sessionID, newMessage, runID, userParts, firstTurn)
	if err != nil {
		return nil, err
	}
	if attachErr != nil {
		s.persistAndSealFailedTurn(sessionID, runID, attachErr)
		return nil, attachErr
	}
	if err := s.errIfRunCancelled(sessionID, runID); err != nil {
		s.persistCancelledChatTurn(sessionID, runID, userMsg.ID)
		return nil, err
	}

	cfg, err := s.GetConfig()
	if err != nil {
		s.persistAndSealFailedTurn(sessionID, runID, err)
		return nil, err
	}
	if !cfg.Enabled {
		s.persistAndSealFailedTurn(sessionID, runID, ErrAINotEnabled)
		return nil, ErrAINotEnabled
	}
	if err := s.ensureEngine(cfg, req.ProviderID); err != nil {
		s.logger.Error("AI engine not ready",
			zap.String("sessionId", sessionID),
			zap.String("detail", err.Error()),
		)
		s.persistAndSealFailedTurn(sessionID, runID, err)
		return nil, err
	}
	s.engineMu.Lock()
	eng := s.engine
	s.engineMu.Unlock()
	if eng == nil {
		err := usererr.Coded("ai.engine_not_ready", "AI engine is not ready")
		s.persistAndSealFailedTurn(sessionID, runID, err)
		return nil, err
	}
	// After engine is ready: refine in parallel with the rest of Chat/Run.
	// Starting earlier (in insert) races cold start — engineReady is still false.
	if firstTurn {
		if truncated := truncateSessionTitle(newMessage); truncated != NewSessionTitleID {
			go s.refineSessionTitle(sessionID, truncated, newMessage)
		}
	}
	// Short timeout: do not block Chat for a full MCP reconnect budget.
	ctxMCP, cancelMCP := context.WithTimeout(context.Background(), 10*time.Second)
	if err := eng.EnsureMCPToolsConnected(ctxMCP); err != nil {
		s.logger.Warn("ensure mcp tools failed", zap.Error(err))
	}
	cancelMCP()
	if err := s.errIfRunCancelled(sessionID, runID); err != nil {
		s.persistCancelledChatTurn(sessionID, runID, userMsg.ID)
		return nil, err
	}

	_ = s.StopGeneration(sessionID)
	// Previous run must be sealed before we build the prompt so history does not
	// include an in-flight tool round. If it hangs, steal: ForceFinalize + drop.
	s.waitSessionRunIdle(sessionID, 2*time.Second)
	s.forceFinalizeSessionRun(sessionID)
	s.sealOrphanRuns(sessionID)
	s.runsMu.Lock()
	delete(s.coldApprovals, sessionID)
	s.runsMu.Unlock()

	messages, err = s.listSealedChatMessages(sessionID)
	if err != nil {
		s.persistAndSealFailedTurn(sessionID, runID, err)
		return nil, err
	}
	if ai.TurnHasInterrupt(messages) {
		err := usererr.Coded("ai.approval_pending", "Resolve the pending tool approval before sending a new message")
		s.persistAndSealFailedTurn(sessionID, runID, err)
		return nil, err
	}

	linkID, sshCtx, serialCtx, remoteInfo := s.resolveSSHContext(req.SSHContext)
	enableSSH := sshCtx != nil
	snap := eng.Snapshot()
	allowDirs := snap.AllowDirs
	enableFS := snap.EnableFS
	webSearch, err := s.resolveWebSearchRuntime(cfg)
	if err != nil {
		s.persistAndSealFailedTurn(sessionID, runID, err)
		return nil, err
	}
	if !snap.EnableWebSearch {
		webSearch = tool.WebSearchRuntime{}
	}
	enableWebSearch := webSearch.APIKey != "" && tool.ValidSearchProvider(webSearch.Provider)
	planJSON := ""
	if session, err := s.sessionRepo.GetSession(context.Background(), sessionID); err == nil {
		planJSON = session.PlanJSON
	}
	aiReq := &ai.AgentRequest{
		Messages: messages,
		NewParts: userParts,
		SystemPrompt: ai.BuildSystemPromptOpts(ai.PromptOptions{
			SSH:             sshCtx,
			Serial:          serialCtx,
			Remote:          remoteInfo,
			EnableSSH:       enableSSH,
			EnableFS:        enableFS,
			AllowDirs:       allowDirs,
			EnableWebSearch: enableWebSearch,
			PlanJSON:        planJSON,
			UILanguage:      i18n.Language(),
			Ask:             ai.IsAskMode(req.Mode),
		}),
		EnableSSH: enableSSH,
		LinkID:    linkID,
		Mode:      ai.NormalizeMode(req.Mode),
	}

	ctx, cancel := context.WithCancel(context.Background())
	persister := newTurnPersister(s.sessionRepo, s.logger, sessionID, runID, userMsg.ID)
	run := &agentRun{
		runID:     runID,
		cancel:    cancel,
		approvals: make(map[string]chan approvalDecision),
		persister: persister,
	}
	s.runsMu.Lock()
	if _, ok := s.cancelled[runID]; ok {
		s.runsMu.Unlock()
		cancel()
		s.logger.Info("AI generation stopped before start",
			zap.String("sessionId", sessionID),
			zap.String("runId", runID),
		)
		s.persistCancelledChatTurn(sessionID, runID, userMsg.ID)
		return nil, ErrGenerationStopped
	}
	s.runs[sessionID] = run
	s.runsMu.Unlock()
	defer func() {
		cancel()
		s.runsMu.Lock()
		if s.runs[sessionID] == run {
			delete(s.runs, sessionID)
		}
		s.runsMu.Unlock()
		run.mu.Lock()
		stopped := run.userStopped
		for id, ch := range run.approvals {
			close(ch)
			delete(run.approvals, id)
		}
		run.mu.Unlock()
		reason := ""
		if stopped {
			reason = "cancelled"
		}
		s.emitAIStream(AIStreamChunkData{SessionID: sessionID, Type: ai.EventDone, Reason: reason})
	}()

	host := &aiHost{svc: s, run: run}
	rd := ai.RunDeps{
		Tools: tool.Deps{
			LinkID:           linkID,
			SSH:              host,
			ArmSSHExecCancel: host.ArmSSHExecCancel,
			Screen:           s.screenFor(linkID),
			TerminalExec:     tool.NewTerminalExecSet(),
			AllowedDirs:      allowDirs,
			WebSearch:        webSearch,
			PlanState:        tool.NewPlanState(planJSON),
			OnPlanUpsert: func(planJSON string) error {
				return s.sessionRepo.UpdateSessionPlan(context.Background(), sessionID, planJSON)
			},
		},
		WaitApprovals: func(ctx context.Context, pending []ai.PendingApproval) ([]ai.ApprovalDecision, error) {
			return s.waitApprovals(ctx, run, pending)
		},
		OnCheckpoint: persister.Checkpoint,
	}

	aiResp, err := eng.Run(ctx, aiReq, rd, func(ev ai.StreamEvent) error {
		if ev.Type == ai.EventTextDelta && ev.Delta != "" {
			persister.UpsertStreamingText(ev.Delta)
		}
		if !s.isCurrentRun(sessionID, run) {
			return nil
		}
		if ev.Type != ai.EventTextDelta && ev.Type != ai.EventReasoningDelta {
			s.logger.Debug("ai stream",
				zap.String("sessionId", sessionID),
				zap.String("type", ev.Type),
				zap.String("tool", ev.ToolName),
				zap.String("approvalId", ev.ApprovalID),
			)
		}
		s.emitAIStream(AIStreamChunkData{
			SessionID:  sessionID,
			Type:       ev.Type,
			ID:         ev.ID,
			Delta:      ev.Delta,
			ToolCallID: ev.ToolCallID,
			ToolName:   ev.ToolName,
			ApprovalID: ev.ApprovalID,
			Input:      jsonValue(ev.Input),
			Output:     jsonValue(ev.Output),
			ErrorText:  ev.ErrorText,
			Reason:     ev.Reason,
		})
		return nil
	})
	run.mu.Lock()
	userStopped := run.userStopped
	run.mu.Unlock()

	if err != nil {
		if isChatStopped(err, ctx) || userStopped {
			s.logger.Info("AI generation stopped",
				zap.String("sessionId", sessionID),
				zap.String("runId", runID),
			)
			if _, perr := persister.Finalize(aiResp, true); perr != nil {
				s.logger.Error("persist stopped AI turn failed",
					zap.String("sessionId", sessionID),
					zap.Error(perr),
				)
			}
			return nil, ErrGenerationStopped
		}
		msg := ai.PublicGenerateError(err)
		s.logger.Error("AI chat failed",
			zap.String("sessionId", sessionID),
			zap.String("error", msg),
			zap.String("detail", err.Error()),
		)
		if s.isCurrentRun(sessionID, run) {
			s.emitAIStream(AIStreamChunkData{
				SessionID: sessionID,
				Type:      ai.EventTextDelta,
				Delta:     msg,
			})
		}
		persistResp := aiResp
		if aiResp == nil || !ai.TurnHasInterrupt(aiResp.Turn) {
			persistResp = mergeErrorIntoResponse(aiResp, msg)
		}
		last, perr := persister.Finalize(persistResp, false)
		if perr != nil {
			s.logger.Error("persist failed AI turn failed",
				zap.String("sessionId", sessionID),
				zap.Error(perr),
			)
			return nil, perr
		}
		if last == nil {
			last = s.persistSealedModelFallback(sessionID, msg)
		}
		return &ChatResponse{Message: *toAIMessage(last)}, nil
	}

	// Soft-deny stop lets Genkit Resume finish successfully; still mark the turn cancelled.
	last, persistErr := persister.Finalize(aiResp, userStopped)
	if persistErr != nil {
		return nil, persistErr
	}
	if last == nil {
		content := ""
		if aiResp != nil {
			content = aiResp.Content
		}
		last = s.persistSealedModelFallback(sessionID, content)
	}
	return &ChatResponse{Message: *toAIMessage(last)}, nil
}

// insertUserChatMessage writes the user turn immediately so a later pre-run
// failure still leaves the send in SQLite. Also sets the session title on first use.
func (s *Service) insertUserChatMessage(sessionID, newMessage, runID string, userParts []*genkitAI.Part, updateTitle bool) (*database.AIMessage, error) {
	userMsg := &database.AIMessage{
		SessionID: sessionID,
		Role:      ai.RoleUser,
		Content:   newMessage,
		Parts:     ai.MarshalParts(userParts),
		RunID:     runID,
		Timestamp: time.Now(),
	}
	if err := s.sessionRepo.CreateMessage(context.Background(), userMsg); err != nil {
		return nil, err
	}
	if updateTitle {
		if session, err := s.sessionRepo.GetSession(context.Background(), sessionID); err == nil && isNewSessionTitle(session.Title) {
			truncated := truncateSessionTitle(newMessage)
			session.Title = truncated
			if err := s.sessionRepo.UpdateSession(context.Background(), session); err != nil {
				if database.IsStorageError(err) {
					s.logger.Error("persist truncated session title failed",
						zap.String("sessionId", sessionID),
						zap.Error(err),
					)
				} else {
					s.logger.Warn("persist truncated session title failed",
						zap.String("sessionId", sessionID),
						zap.Error(err),
					)
				}
			} else {
				s.emitSessionTitle(sessionID, truncated)
			}
		}
	}
	return userMsg, nil
}

func (s *Service) emitSessionTitle(sessionID, title string) {
	s.emitAIStream(AIStreamChunkData{
		SessionID: sessionID,
		Type:      ai.EventSessionTitle,
		Title:     title,
	})
}

// refineSessionTitle asks the model for a short title and replaces the truncated
// placeholder when it still matches. Uses an independent timeout context so
// stopping the main Chat does not cancel title generation.
func (s *Service) refineSessionTitle(sessionID, truncated, newMessage string) {
	if truncated == NewSessionTitleID {
		return
	}
	s.engineMu.Lock()
	engine := s.engine
	ready := engine != nil && engine.IsEnabled()
	s.engineMu.Unlock()
	if !ready {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), sessionTitleRefineTimeout)
	defer cancel()

	title, err := engine.GenerateTitle(ctx, newMessage)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			s.logger.Warn("session title refine timed out",
				zap.String("sessionId", sessionID),
			)
			return
		}
		s.logger.Warn("session title refine failed",
			zap.String("sessionId", sessionID),
			zap.Error(err),
		)
		return
	}
	if title == truncated {
		return
	}

	err = s.sessionRepo.UpdateSessionTitleIf(context.Background(), sessionID, truncated, title)
	if err != nil {
		if database.IsNotFound(err) {
			return
		}
		if database.IsStorageError(err) {
			s.logger.Error("session title refine persist failed",
				zap.String("sessionId", sessionID),
				zap.Error(err),
			)
			return
		}
		s.logger.Warn("session title refine persist failed",
			zap.String("sessionId", sessionID),
			zap.Error(err),
		)
		return
	}
	s.emitSessionTitle(sessionID, title)
}

// persistableChatErrorText is the assistant bubble text for a failed turn.
// Prefer i18n of a usererr code; never store the JSON RPC Error() payload.
func persistableChatErrorText(err error) string {
	if err == nil || errors.Is(err, ErrGenerationStopped) {
		return ""
	}
	if ue, ok := usererr.As(err); ok {
		return persistableUserError(ue.Code, ue.Message)
	}
	if p, ok := usererr.Parse(err.Error()); ok {
		return persistableUserError(p.Code, p.Message)
	}
	if database.IsStorageError(err) {
		return persistableUserError(usererr.StorageErrorCode, usererr.StorageErrorText)
	}
	return err.Error()
}

// persistableUserError maps a coded user error to catalog text, then English fallback.
func persistableUserError(code, message string) string {
	if code != "" {
		if t := i18n.T(code); t != "" && t != code {
			return t
		}
	}
	if message != "" {
		return message
	}
	return code
}

// persistSealedModelFallback inserts a sealed (empty run_id) model row when
// Finalize succeeded but returned no last message. Empty content is not written.
func (s *Service) persistSealedModelFallback(sessionID, content string) *database.AIMessage {
	model := &database.AIMessage{
		SessionID: sessionID,
		Role:      ai.RoleModel,
		Content:   content,
		Parts:     ai.UserTextPartsJSON(content),
		Timestamp: time.Now(),
	}
	if content == "" {
		return model
	}
	if err := s.sessionRepo.CreateMessage(context.Background(), model); err != nil {
		s.logger.Error("persist fallback assistant message",
			zap.String("sessionId", sessionID),
			zap.Error(err),
		)
	}
	return model
}

// persistCancelledChatTurn seals a user send that was stopped before engine.Run.
func (s *Service) persistCancelledChatTurn(sessionID, runID, userMsgID string) {
	s.persistAndSealFailedTurn(sessionID, runID, ErrGenerationStopped)
	s.markMessageCancelled(sessionID, userMsgID)
}

// persistAndSealFailedTurn stores a model error for the current run_id and seals
// the turn so the user message is not left unsealed after a pre-engine failure.
func (s *Service) persistAndSealFailedTurn(sessionID, runID string, fail error) {
	text := persistableChatErrorText(fail)
	if text != "" {
		model := &database.AIMessage{
			SessionID: sessionID,
			Role:      ai.RoleModel,
			Content:   text,
			Parts:     ai.UserTextPartsJSON(text),
			RunID:     runID,
			Timestamp: time.Now(),
		}
		if err := s.sessionRepo.CreateMessage(context.Background(), model); err != nil {
			s.logger.Error("persist failed assistant message",
				zap.String("sessionId", sessionID),
				zap.Error(err),
			)
		}
	}
	if err := s.sessionRepo.SealRunMessages(context.Background(), sessionID, runID); err != nil {
		s.logger.Error("seal failed chat turn",
			zap.String("sessionId", sessionID),
			zap.Error(err),
		)
	}
}

// mergeErrorIntoResponse appends a public error as a trailing model message
// so Finalize can persist a failed generate the same way as a normal turn.
func mergeErrorIntoResponse(resp *ai.AgentResponse, msg string) *ai.AgentResponse {
	out := &ai.AgentResponse{}
	if resp != nil {
		out.Turn = append([]ai.ChatMessage(nil), resp.Turn...)
		out.Content = resp.Content
	}
	if n := len(out.Turn); n > 0 && out.Turn[n-1].Role == ai.RoleModel && out.Turn[n-1].Content == msg {
		out.Content = msg
		return out
	}
	out.Turn = append(out.Turn, ai.ChatMessage{
		Role:    ai.RoleModel,
		Content: msg,
		Parts:   ai.UserTextPartsJSON(msg),
	})
	out.Content = msg
	return out
}

func isChatStopped(err error, ctx context.Context) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	if ctx == nil {
		return false
	}
	return errors.Is(ctx.Err(), context.Canceled) || errors.Is(ctx.Err(), context.DeadlineExceeded)
}

func (s *Service) isCurrentRun(sessionID string, run *agentRun) bool {
	s.runsMu.Lock()
	defer s.runsMu.Unlock()
	return run != nil && s.runs[sessionID] == run
}

func (s *Service) emitAIStream(data AIStreamChunkData) {
	if s.emit != nil {
		s.emit(data)
	}
}

// waitSessionRunIdle waits until no agentRun is registered for sessionID, or timeout.
func (s *Service) waitSessionRunIdle(sessionID string, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		s.runsMu.Lock()
		_, busy := s.runs[sessionID]
		s.runsMu.Unlock()
		if !busy {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// forceFinalizeSessionRun steals a still-registered run after wait timed out: persists
// whatever was checkpointed/streamed, marks the persister sealed, and removes the run
// so a later Chat cannot orphan-seal the same run_id while Finalize is in flight.
func (s *Service) forceFinalizeSessionRun(sessionID string) {
	s.runsMu.Lock()
	run := s.runs[sessionID]
	if run == nil {
		s.runsMu.Unlock()
		return
	}
	delete(s.runs, sessionID)
	s.runsMu.Unlock()

	s.stopAgentRun(run, true)
	if run.persister != nil {
		// Steal abandons the turn for a new Chat; deny leftover approval holds.
		if _, err := run.persister.ForceFinalize(true); err != nil {
			s.logger.Error("force finalize superseded AI turn failed",
				zap.String("sessionId", sessionID),
				zap.String("runId", run.runID),
				zap.Error(err),
			)
		}
	}
	// Soft-deny may have left the engine ctx live (resume in flight); abort leftover work.
	run.cancel()
}

func (s *Service) markMessageCancelled(sessionID, msgID string) {
	if msgID == "" {
		return
	}
	if uerr := s.sessionRepo.UpdateMessageStatus(context.Background(), msgID, database.MessageStatusCancelled); uerr != nil {
		s.logger.Error("mark cancelled user message failed",
			zap.String("sessionId", sessionID),
			zap.Error(uerr),
		)
	}
}

// liveRunIDs returns run IDs currently registered in memory.
func (s *Service) liveRunIDs() map[string]struct{} {
	s.runsMu.Lock()
	defer s.runsMu.Unlock()
	out := make(map[string]struct{}, len(s.runs))
	for _, run := range s.runs {
		if run != nil && run.runID != "" {
			out[run.runID] = struct{}{}
		}
	}
	return out
}

// RecoverOrphanTurns seals any unsealed run_id rows left by a crash (no live run).
func (s *Service) RecoverOrphanTurns() {
	s.sealOrphanRuns("")
}

// sealOrphanRuns finalizes DB rows with non-empty run_id that have no live agentRun.
// If sessionID is non-empty, only that session is scanned.
func (s *Service) sealOrphanRuns(sessionID string) {
	refs, err := s.sessionRepo.ListUnsealedRuns(context.Background(), sessionID)
	if err != nil {
		s.logger.Error("list unsealed AI runs failed", zap.Error(err))
		return
	}
	live := s.liveRunIDs()
	for _, ref := range refs {
		if _, ok := live[ref.RunID]; ok {
			continue
		}
		if err := s.sealOrphanRun(ref.SessionID, ref.RunID); err != nil {
			s.logger.Error("seal orphan AI run failed",
				zap.String("sessionId", ref.SessionID),
				zap.String("runId", ref.RunID),
				zap.Error(err),
			)
		}
	}
}

func (s *Service) sealOrphanRun(sessionID, runID string) error {
	msgs, err := s.sessionRepo.ListMessagesByRunID(context.Background(), sessionID, runID)
	if err != nil {
		return err
	}
	var turn []ai.ChatMessage
	var userIDs []string
	var modelToolIDs []string
	for _, m := range msgs {
		if m == nil {
			continue
		}
		switch m.Role {
		case ai.RoleUser:
			userIDs = append(userIDs, m.ID)
		case ai.RoleModel, ai.RoleTool:
			turn = append(turn, ai.ChatMessage{Role: m.Role, Content: m.Content, Parts: m.Parts, Status: m.Status})
			modelToolIDs = append(modelToolIDs, m.ID)
		}
	}
	return persistCancelledRunTurn(s.sessionRepo, s.logger, sessionID, runID, turn, modelToolIDs, userIDs)
}

// FlushAndStop cancels active runs, force-finalizes stragglers, and seals orphans before DB close.
func (s *Service) FlushAndStop() {
	s.runsMu.Lock()
	runs := make([]*agentRun, 0, len(s.runs))
	for _, run := range s.runs {
		if run != nil {
			runs = append(runs, run)
		}
	}
	s.runsMu.Unlock()
	for _, run := range runs {
		s.stopAgentRun(run, false)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s.runsMu.Lock()
		n := len(s.runs)
		s.runsMu.Unlock()
		if n == 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	s.runsMu.Lock()
	leftover := make([]*agentRun, 0, len(s.runs))
	for sid, run := range s.runs {
		if run != nil {
			leftover = append(leftover, run)
		}
		delete(s.runs, sid)
	}
	s.runsMu.Unlock()
	for _, run := range leftover {
		if run.persister != nil {
			// Shutdown is not a user stop: keep interrupt holds for cold resume.
			if _, err := run.persister.ForceFinalize(false); err != nil {
				s.logger.Error("force finalize AI turn failed",
					zap.String("runId", run.runID),
					zap.Error(err),
				)
			}
		}
		run.cancel()
	}
	s.RecoverOrphanTurns()
}

// RespondToolApproval unblocks a pending tool approval for the session.
// With a live Chat it feeds WaitApprovals; otherwise it accumulates cold decisions
// and Resume until complete or the next interrupt (no stream events without a subscriber).
func (s *Service) RespondToolApproval(req *ToolApprovalRequest) error {
	if req == nil {
		return usererr.Coded("ai.request_nil", "Request is missing")
	}
	sessionID := strings.TrimSpace(req.SessionID)
	approvalID := strings.TrimSpace(req.ApprovalID)
	if sessionID == "" || approvalID == "" {
		return usererr.Coded("ai.approval_ids_required", "Session and approval ID are required")
	}
	s.runsMu.Lock()
	run := s.runs[sessionID]
	s.runsMu.Unlock()
	if run != nil {
		run.mu.Lock()
		ch := run.approvals[approvalID]
		run.mu.Unlock()
		if ch == nil {
			return usererr.Coded("ai.approval_unknown", "Unknown or expired approval")
		}
		select {
		case ch <- approvalDecision{Approved: req.Approved, Reason: req.Reason, Terminal: req.Terminal}:
			return nil
		default:
			return usererr.Coded("ai.approval_resolved", "This approval was already resolved")
		}
	}
	return s.coldRespondToolApproval(sessionID, approvalID, req.Approved, req.Reason, req.Terminal, req.SSHContext, req.Mode)
}

// StopGeneration cancels the active agent run for a session.
// While ToolApproval holds are open, soft-deny them so Genkit can Resume; only hard-cancel
// when there is no pending approval (e.g. mid-stream text).
func (s *Service) StopGeneration(sessionID string) error {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return usererr.Coded("ai.session_required", "Session is required")
	}
	s.runsMu.Lock()
	run := s.runs[sessionID]
	s.runsMu.Unlock()
	s.stopAgentRun(run, true)
	return nil
}

// CancelSSHExec cancels only the in-flight run_ssh_command Exec for the session.
// It does not stop the agent run or deny pending approvals.
// Idle calls (no Exec and not between approve→Exec) are no-ops so a late Stop
// click cannot poison the next command via a sticky abort flag.
func (s *Service) CancelSSHExec(sessionID string) error {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return usererr.Coded("ai.session_required", "Session is required")
	}
	s.runsMu.Lock()
	run := s.runs[sessionID]
	s.runsMu.Unlock()
	if run == nil {
		return nil
	}
	run.mu.Lock()
	cancel := run.execCancel
	if cancel != nil {
		run.mu.Unlock()
		cancel()
		return nil
	}
	if run.execPending {
		run.execAbort = true
	}
	run.mu.Unlock()
	return nil
}

// CancelChat stops a specific send. If the run is already registered it is
// stopped through stopAgentRun (soft-deny the holds, then cancel). Otherwise
// runID is marked so Chat can refuse to start.
func (s *Service) CancelChat(sessionID, runID string) error {
	sessionID = strings.TrimSpace(sessionID)
	runID = strings.TrimSpace(runID)
	if sessionID == "" || runID == "" {
		return usererr.Coded("ai.session_run_required", "Session and run ID are required")
	}
	s.runsMu.Lock()
	run := s.runs[sessionID]
	if run != nil && run.runID == runID {
		s.runsMu.Unlock()
		s.stopAgentRun(run, true)
		return nil
	}
	// Not registered yet (or a different run is active): remember for Chat's start checks.
	s.cancelled[runID] = struct{}{}
	s.runsMu.Unlock()
	// Bound pre-register marks so a late CancelChat after Chat finished cannot leak forever.
	time.AfterFunc(time.Minute, func() { s.clearCancelledRun(runID) })
	return nil
}

func (s *Service) isRunCancelled(runID string) bool {
	if runID == "" {
		return false
	}
	s.runsMu.Lock()
	_, ok := s.cancelled[runID]
	s.runsMu.Unlock()
	return ok
}

func (s *Service) errIfRunCancelled(sessionID, runID string) error {
	if !s.isRunCancelled(runID) {
		return nil
	}
	s.logger.Info("AI generation stopped before start",
		zap.String("sessionId", sessionID),
		zap.String("runId", runID),
	)
	return ErrGenerationStopped
}

func (s *Service) clearCancelledRun(runID string) {
	if runID == "" {
		return
	}
	s.runsMu.Lock()
	delete(s.cancelled, runID)
	s.runsMu.Unlock()
}

// stopAgentRun is the shared stop path for CancelChat / StopGeneration / shutdown.
// Pending ToolApproval holds always get a soft-deny first, so the engine still
// emits the denied tool outputs and the UI can close those cards. A user stop
// then cancels the run context as well: leaving it live let Genkit resume the
// turn and stream more output, so the first Stop click only paused the approval.
// Shutdown keeps the graceful order — FlushAndStop finalizes, then cancels.
// userStop is true for the composer Stop button (mark the turn cancelled).
func (s *Service) stopAgentRun(run *agentRun, userStop bool) {
	if run == nil {
		return
	}
	run.mu.Lock()
	if userStop {
		run.userStopped = true
	}
	pending := len(run.approvals) > 0
	for _, ch := range run.approvals {
		select {
		case ch <- approvalDecision{Approved: false, Reason: "stopped"}:
		default:
		}
	}
	execCancel := run.execCancel
	run.execPending = false
	run.execAbort = false
	run.mu.Unlock()
	if execCancel != nil {
		execCancel()
	}
	if userStop || !pending {
		run.cancel()
	}
}

// waitApprovals registers channels for each hold and blocks until all are decided.
// On ctx cancel, missing decisions become soft-deny (Reason:stopped) so Resume can finish.
func (s *Service) waitApprovals(ctx context.Context, run *agentRun, pending []ai.PendingApproval) ([]ai.ApprovalDecision, error) {
	if run == nil {
		return nil, usererr.Coded("ai.no_active_generation", "No active generation")
	}
	type slot struct {
		id string
		ch chan approvalDecision
	}
	slots := make([]slot, 0, len(pending))
	run.mu.Lock()
	for _, p := range pending {
		id := strings.TrimSpace(p.ApprovalID)
		if id == "" {
			continue
		}
		ch := run.approvals[id]
		if ch == nil {
			ch = make(chan approvalDecision, 1)
			run.approvals[id] = ch
		}
		slots = append(slots, slot{id: id, ch: ch})
	}
	run.mu.Unlock()
	defer func() {
		run.mu.Lock()
		for _, sl := range slots {
			delete(run.approvals, sl.id)
		}
		run.mu.Unlock()
	}()

	out := make([]ai.ApprovalDecision, 0, len(slots))
	for i, sl := range slots {
		select {
		case d, ok := <-sl.ch:
			if !ok {
				out = append(out, ai.ApprovalDecision{ApprovalID: sl.id, Approved: false, Reason: "stopped"})
			} else {
				out = append(out, ai.ApprovalDecision{ApprovalID: sl.id, Approved: d.Approved, Reason: d.Reason, Terminal: d.Terminal})
			}
		case <-ctx.Done():
			// Prefer a decision already buffered; otherwise soft-deny.
			select {
			case d, ok := <-sl.ch:
				if ok {
					out = append(out, ai.ApprovalDecision{ApprovalID: sl.id, Approved: d.Approved, Reason: d.Reason, Terminal: d.Terminal})
				} else {
					out = append(out, ai.ApprovalDecision{ApprovalID: sl.id, Approved: false, Reason: "stopped"})
				}
			default:
				out = append(out, ai.ApprovalDecision{ApprovalID: sl.id, Approved: false, Reason: "stopped"})
			}
			for _, rest := range slots[i+1:] {
				select {
				case d, ok := <-rest.ch:
					if ok {
						out = append(out, ai.ApprovalDecision{ApprovalID: rest.id, Approved: d.Approved, Reason: d.Reason, Terminal: d.Terminal})
						continue
					}
				default:
				}
				out = append(out, ai.ApprovalDecision{ApprovalID: rest.id, Approved: false, Reason: "stopped"})
			}
			return out, nil
		}
	}
	return out, nil
}

func (s *Service) coldRespondToolApproval(sessionID, approvalID string, approved bool, reason string, terminal bool, sshCtx *SSHContext, mode string) error {
	s.runsMu.Lock()
	if s.coldApprovals[sessionID] == nil {
		s.coldApprovals[sessionID] = make(map[string]approvalDecision)
	}
	s.coldApprovals[sessionID][approvalID] = approvalDecision{Approved: approved, Reason: reason, Terminal: terminal}
	pendingMap := s.coldApprovals[sessionID]
	s.runsMu.Unlock()

	history, err := s.sessionRepo.ListMessages(context.Background(), sessionID)
	if err != nil {
		return err
	}
	messages := make([]ai.ChatMessage, 0, len(history))
	for _, msg := range history {
		if msg.RunID != "" {
			continue
		}
		messages = append(messages, ai.ChatMessage{Role: msg.Role, Content: msg.Content, Parts: msg.Parts})
	}
	holds := ai.PendingInterruptsFromHistory(messages)
	if len(holds) == 0 {
		s.runsMu.Lock()
		delete(s.coldApprovals, sessionID)
		s.runsMu.Unlock()
		return usererr.Coded("ai.no_pending_approval", "No pending tool approval for this session")
	}
	for _, h := range holds {
		if _, ok := pendingMap[h.ApprovalID]; !ok {
			return nil // wait for remaining MUI responses
		}
	}
	decisions := make([]ai.ApprovalDecision, 0, len(holds))
	for _, h := range holds {
		d := pendingMap[h.ApprovalID]
		decisions = append(decisions, ai.ApprovalDecision{
			ApprovalID: h.ApprovalID, Approved: d.Approved, Reason: d.Reason, Terminal: d.Terminal,
		})
	}
	s.runsMu.Lock()
	delete(s.coldApprovals, sessionID)
	s.runsMu.Unlock()

	resumeParts := ai.BuildResumeParts(messages, decisions)
	if len(resumeParts) == 0 {
		return usererr.Coded("ai.resume_parts_failed", "Unable to resume this turn")
	}
	claimIDs := trailingTurnMessageIDs(history)
	if len(claimIDs) == 0 {
		return usererr.Coded("ai.interrupt_rows_missing", "Interrupted turn data is missing; cannot resume")
	}
	return s.runColdResume(sessionID, messages, resumeParts, claimIDs, decisions, sshCtx, mode)
}

// trailingTurnMessageIDs returns sealed model/tool ids after the last user message (interrupted turn).
func trailingTurnMessageIDs(rows []*database.AIMessage) []string {
	var ids []string
	for i := len(rows) - 1; i >= 0; i-- {
		m := rows[i]
		if m == nil || m.RunID != "" {
			continue
		}
		switch m.Role {
		case ai.RoleUser, ai.RoleSystem:
			slices.Reverse(ids)
			return ids
		case ai.RoleModel, ai.RoleTool:
			ids = append(ids, m.ID)
		}
	}
	slices.Reverse(ids)
	return ids
}

func (s *Service) runColdResume(sessionID string, messages []ai.ChatMessage, resumeParts []*genkitAI.Part, claimIDs []string, decisions []ai.ApprovalDecision, sshCtx *SSHContext, mode string) error {
	cfg, err := s.GetConfig()
	if err != nil {
		return err
	}
	if !cfg.Enabled {
		return ErrAINotEnabled
	}
	if err := s.ensureEngine(cfg, ""); err != nil {
		return err
	}
	s.engineMu.Lock()
	eng := s.engine
	s.engineMu.Unlock()
	if eng == nil {
		return usererr.Coded("ai.engine_not_ready", "AI engine is not ready")
	}

	runID := uuid.New().String()
	ctx, cancel := context.WithCancel(context.Background())
	persister := newTurnPersister(s.sessionRepo, s.logger, sessionID, runID, "")
	run := &agentRun{
		runID:     runID,
		cancel:    cancel,
		approvals: make(map[string]chan approvalDecision),
		persister: persister,
	}
	// Take the session slot before claiming rows so two cold resumes cannot race SetMessagesRunID.
	s.runsMu.Lock()
	if _, busy := s.runs[sessionID]; busy {
		s.runsMu.Unlock()
		cancel()
		return usererr.Coded("ai.generation_active", "A generation is already running for this session")
	}
	s.runs[sessionID] = run
	s.runsMu.Unlock()
	defer func() {
		cancel()
		s.runsMu.Lock()
		if s.runs[sessionID] == run {
			delete(s.runs, sessionID)
		}
		s.runsMu.Unlock()
		run.mu.Lock()
		stopped := run.userStopped
		for id, ch := range run.approvals {
			close(ch)
			delete(run.approvals, id)
		}
		run.mu.Unlock()
		reason := ""
		if stopped {
			reason = "cancelled"
		}
		s.emitAIStream(AIStreamChunkData{SessionID: sessionID, Type: ai.EventDone, Reason: reason})
	}()

	if err := s.sessionRepo.SetMessagesRunID(context.Background(), runID, claimIDs); err != nil {
		return err
	}

	ctxMCP, cancelMCP := context.WithTimeout(context.Background(), 10*time.Second)
	if err := eng.EnsureMCPToolsConnected(ctxMCP); err != nil {
		s.logger.Warn("ensure mcp tools failed (cold resume)", zap.Error(err))
	}
	cancelMCP()

	linkID, sshPrompt, serialPrompt, remoteInfo := s.resolveSSHContext(sshCtx)
	enableSSH := sshPrompt != nil
	snap := eng.Snapshot()
	webSearch, err := s.resolveWebSearchRuntime(cfg)
	if err != nil {
		return err
	}
	if !snap.EnableWebSearch {
		webSearch = tool.WebSearchRuntime{}
	}
	enableWebSearch := webSearch.APIKey != "" && tool.ValidSearchProvider(webSearch.Provider)
	planJSON := ""
	if session, err := s.sessionRepo.GetSession(context.Background(), sessionID); err == nil {
		planJSON = session.PlanJSON
	}
	host := &aiHost{svc: s, run: run}
	terminalExec := tool.NewTerminalExecSet()
	// Cold resume bypasses the engine's live decision loop, so terminal-mode
	// marks must be applied here before Run executes the resumed tools.
	for _, d := range decisions {
		if d.Approved && d.Terminal {
			terminalExec.Mark(d.ApprovalID)
		}
	}
	rd := ai.RunDeps{
		Tools: tool.Deps{
			LinkID:           linkID,
			ArmSSHExecCancel: host.ArmSSHExecCancel,
			SSH:              host,
			Screen:           s.screenFor(linkID),
			TerminalExec:     terminalExec,
			AllowedDirs:      snap.AllowDirs,
			WebSearch:        webSearch,
			PlanState:        tool.NewPlanState(planJSON),
			OnPlanUpsert: func(planJSON string) error {
				return s.sessionRepo.UpdateSessionPlan(context.Background(), sessionID, planJSON)
			},
		},
		WaitApprovals: func(ctx context.Context, pending []ai.PendingApproval) ([]ai.ApprovalDecision, error) {
			return s.waitApprovals(ctx, run, pending)
		},
		OnCheckpoint: persister.Checkpoint,
	}
	aiReq := &ai.AgentRequest{
		Messages: messages,
		SystemPrompt: ai.BuildSystemPromptOpts(ai.PromptOptions{
			SSH:             sshPrompt,
			Serial:          serialPrompt,
			Remote:          remoteInfo,
			EnableSSH:       enableSSH,
			EnableFS:        snap.EnableFS,
			AllowDirs:       snap.AllowDirs,
			EnableWebSearch: enableWebSearch,
			PlanJSON:        planJSON,
			UILanguage:      i18n.Language(),
			Ask:             ai.IsAskMode(mode),
		}),
		EnableSSH:   enableSSH,
		LinkID:      linkID,
		ResumeParts: resumeParts,
		Mode:        ai.NormalizeMode(mode),
	}

	aiResp, runErr := eng.Run(ctx, aiReq, rd, func(ev ai.StreamEvent) error {
		if ev.Type == ai.EventTextDelta && ev.Delta != "" {
			persister.UpsertStreamingText(ev.Delta)
		}
		return nil
	})
	cancelled := isChatStopped(runErr, ctx)
	if _, perr := persister.Finalize(aiResp, cancelled); perr != nil {
		s.logger.Error("persist cold resume failed", zap.String("sessionId", sessionID), zap.Error(perr))
	}
	if runErr != nil && !cancelled {
		if aiResp != nil && ai.TurnHasInterrupt(aiResp.Turn) {
			return nil
		}
		return runErr
	}
	return nil
}

// aiHost adapts SSH for internal/ai tool ports.
type aiHost struct {
	svc *Service
	run *agentRun
}

func (h *aiHost) Exec(ctx context.Context, linkID, command string) (string, error) {
	execCtx, cancel := context.WithCancel(ctx)
	if h.run != nil {
		h.run.mu.Lock()
		h.run.execCancel = cancel
		h.run.execPending = false
		abort := h.run.execAbort
		h.run.execAbort = false // single-shot: do not leak to the next command
		h.run.mu.Unlock()
		if abort {
			cancel()
		}
		defer func() {
			h.run.mu.Lock()
			// Sequential run_ssh_command: this Exec owns the slot for its lifetime.
			h.run.execCancel = nil
			h.run.mu.Unlock()
			cancel()
		}()
	} else {
		defer cancel()
	}
	// timeout=0: no wall-clock limit; cancelled via execCtx (CancelSSHExec or run cancel).
	return h.svc.sshExec(execCtx, linkID, command, 0, ssh.DefaultExecMaxOut)
}

func (h *aiHost) Annotate(ctx context.Context, linkID, notice string) error {
	_ = ctx
	return h.svc.sshAnnotate(linkID, notice)
}

// ArmSSHExecCancel arms CancelSSHExec for the SSH approve→Exec race only.
func (h *aiHost) ArmSSHExecCancel() {
	if h.run == nil {
		return
	}
	h.run.mu.Lock()
	h.run.execPending = true
	h.run.mu.Unlock()
}

func (s *Service) resolveSSHContext(ctx *SSHContext) (linkID string, prompt *ai.SSHPromptContext, serial *ai.SerialPromptContext, info *ssh.RemoteSystemInfo) {
	if s.hub == nil {
		return "", nil, nil, nil
	}
	if ctx != nil {
		linkID = strings.TrimSpace(ctx.LinkID)
	}
	if linkID == "" {
		return "", nil, nil, nil
	}
	proto, ok := s.protocolOf(linkID)
	if !ok {
		return "", nil, nil, nil
	}
	switch proto {
	case termio.ProtocolSSH:
		if ctx == nil {
			return "", nil, nil, nil
		}
		host := strings.TrimSpace(ctx.Host)
		user := strings.TrimSpace(ctx.User)
		if host == "" || user == "" || ctx.Port <= 0 {
			return "", nil, nil, nil
		}
		var remote *ssh.RemoteSystemInfo
		if s.sshMgr != nil {
			remote = s.sshMgr.GetOrFetchRemoteSystemInfo(linkID, host)
		}
		return linkID, &ai.SSHPromptContext{Host: host, Port: ctx.Port, User: user}, nil, remote
	case termio.ProtocolSerial:
		device, baud, ok := s.serialPromptInfo(linkID)
		if !ok {
			return linkID, nil, &ai.SerialPromptContext{}, nil
		}
		return linkID, nil, &ai.SerialPromptContext{Device: device, BaudRate: baud}, nil
	default:
		return "", nil, nil, nil
	}
}

func toAISession(s *database.AISession) *AISession {
	title := s.Title
	if isNewSessionTitle(title) {
		title = NewSessionTitleID
	}
	return &AISession{ID: s.ID, Title: title, CreatedAt: s.CreatedAt.Unix(), UpdatedAt: s.UpdatedAt.Unix()}
}
func toAIMessage(m *database.AIMessage) *AIMessage {
	return &AIMessage{
		ID: m.ID, SessionID: m.SessionID, Role: m.Role, Content: m.Content,
		Parts: m.Parts, Status: m.Status, RunID: m.RunID, Timestamp: m.Timestamp.Unix(),
	}
}

func jsonValue(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return string(raw)
	}
	return v
}
