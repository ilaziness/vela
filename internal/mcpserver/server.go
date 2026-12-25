package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/firebase/genkit/go/genkit"
	genkitmcp "github.com/firebase/genkit/go/plugins/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
	"go.uber.org/zap"

	"github.com/ilaziness/vela/internal/ai"
	"github.com/ilaziness/vela/internal/bookmark"
	"github.com/ilaziness/vela/internal/buildinfo"
	"github.com/ilaziness/vela/internal/ssh"
	"github.com/ilaziness/vela/internal/sshkey"
	"github.com/ilaziness/vela/internal/termio"
)

// Status is the runtime state of the MCP server, surfaced in settings.
type Status struct {
	Running bool   `json:"running"`
	Addr    string `json:"addr"`
	Err     string `json:"err,omitempty"`
}

// Deps are the engine services the MCP tools call into.
type Deps struct {
	Logger      *zap.Logger
	Bookmarks   *bookmark.Service
	SSH         *ssh.Manager
	Hub         *termio.Hub
	GlobalProxy func() ssh.GlobalProxy
	Keys        *sshkey.Service
	// Screen reads a session's terminal screen text; nil disables read_terminal.
	Screen func(linkID string, scrollbackLines int) (string, error)
	// OnStatusChange fires when the runtime state changes asynchronously
	// (for example Serve exits after a successful Start).
	OnStatusChange func()
}

func (d *Deps) logger() *zap.Logger {
	if d.Logger == nil {
		return zap.NewNop()
	}
	return d.Logger
}

// Server exposes Vela tools over MCP streamable HTTP on loopback. The
// Genkit instance is created lazily inside Start so the engine-free tool
// registry never registers the approval-gated builtin AI tools.
type Server struct {
	deps Deps

	// opMu serializes Start/Stop and their blocking network shutdowns. State
	// snapshots use mu and must never wait for shutdown work.
	opMu sync.Mutex

	mu      sync.Mutex
	cfg     ai.MCPServerConfig
	running bool
	addr    string
	lastErr string
	rt      *serverRuntime
}

// serverRuntime owns one started listener/HTTP server generation. Serve
// error handling compares it by pointer so an old goroutine cannot affect a
// restarted server.
type serverRuntime struct {
	cancel   context.CancelFunc // releases the genkit instance's background work (e.g. reflection)
	httpSrv  *http.Server
	listener net.Listener
	stream   *mcpgo.StreamableHTTPServer
}

// New builds a Server; nothing listens until Start.
func New(d Deps) *Server {
	return &Server{deps: d}
}

// sameConfigLocked reports whether the running server already matches cfg
// (normalized; AccessKey plaintext is ignored — only its hash matters).
// Caller holds s.mu.
func (s *Server) sameConfigLocked(cfg ai.MCPServerConfig) bool {
	return s.running &&
		s.cfg.Enabled == cfg.Enabled &&
		s.cfg.Port == cfg.Port &&
		s.cfg.AccessKeyHash == cfg.AccessKeyHash
}

// detachRuntimeLocked marks the server stopped and returns the active
// runtime so the caller can shut it down without holding s.mu. Caller holds
// s.mu.
func (s *Server) detachRuntimeLocked() *serverRuntime {
	rt := s.rt
	s.rt = nil
	s.running = false
	s.addr = ""
	return rt
}

// Start applies cfg: stops the server when disabled, restarts it when the
// effective configuration changed, no-ops when already matching.
func (s *Server) Start(ctx context.Context, cfg ai.MCPServerConfig) error {
	cfg.AccessKey = ""
	cfg.Normalize()

	s.opMu.Lock()
	defer s.opMu.Unlock()

	s.mu.Lock()
	if s.sameConfigLocked(cfg) {
		s.mu.Unlock()
		return nil
	}
	old := s.detachRuntimeLocked()
	s.mu.Unlock()
	shutdownRuntime(old)

	if !cfg.Enabled {
		s.mu.Lock()
		s.cfg = cfg
		s.lastErr = ""
		s.mu.Unlock()
		return nil
	}
	return s.start(ctx, cfg)
}

func (s *Server) setLastErr(err error) {
	s.mu.Lock()
	s.lastErr = err.Error()
	s.mu.Unlock()
}

func (s *Server) start(ctx context.Context, cfg ai.MCPServerConfig) error {
	// genkit.Init derives signal.NotifyContext from ctx and may spawn
	// background work (reflection API in dev); keep a cancel to release it.
	gctx, cancel := context.WithCancel(ctx)
	g := genkit.Init(gctx)
	defineTools(g, &s.deps)
	gm := genkitmcp.NewMCPServer(g, genkitmcp.MCPServerOptions{
		Name:    "vela",
		Version: buildinfo.Version,
	})
	mcpSrv := gm.GetServer()
	if mcpSrv == nil {
		cancel()
		err := errors.New("mcp server setup failed: no MCP server instance")
		s.setLastErr(err)
		return err
	}
	stream := mcpgo.NewStreamableHTTPServer(mcpSrv, mcpgo.WithEndpointPath("/mcp"))

	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(cfg.Port))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		cancel()
		s.setLastErr(err)
		return fmt.Errorf("mcp server listen %s: %w", addr, err)
	}
	httpSrv := &http.Server{
		Handler:           authMiddleware(stream, cfg.AccessKeyHash),
		ReadHeaderTimeout: 10 * time.Second,
	}
	rt := &serverRuntime{
		cancel:   cancel,
		httpSrv:  httpSrv,
		listener: ln,
		stream:   stream,
	}

	s.mu.Lock()
	s.rt = rt
	s.cfg = cfg
	s.running = true
	s.addr = addr
	s.lastErr = ""
	s.mu.Unlock()

	go func() {
		if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.deps.logger().Warn("mcp server serve failed", zap.Error(err))
			if !s.markServeFailed(rt, err) {
				return
			}
			if s.deps.OnStatusChange != nil {
				s.deps.OnStatusChange()
			}
			shutdownRuntime(rt)
		}
	}()

	s.deps.logger().Info("mcp server started", zap.String("addr", addr), zap.Bool("auth", cfg.AccessKeyHash != ""))
	return nil
}

// markServeFailed marks the running server stopped only when rt is still the
// current runtime; a stale goroutine from a restarted listener is ignored.
func (s *Server) markServeFailed(rt *serverRuntime, err error) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rt != rt || !s.running {
		return false
	}
	s.rt = nil
	s.running = false
	s.addr = ""
	s.lastErr = err.Error()
	return true
}

// shutdownRuntime closes one runtime generation without holding s.mu so
// Status stays responsive while HTTP sessions drain.
func shutdownRuntime(rt *serverRuntime) {
	if rt == nil {
		return
	}
	if rt.httpSrv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := rt.httpSrv.Shutdown(ctx); err != nil {
			_ = rt.httpSrv.Close()
		}
		cancel()
	}
	if rt.stream != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		rt.stream.CloseSessions(ctx)
		cancel()
	}
	if rt.listener != nil {
		_ = rt.listener.Close()
	}
	if rt.cancel != nil {
		rt.cancel()
	}
}

// Stop shuts the server down regardless of config.
func (s *Server) Stop() {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	s.mu.Lock()
	rt := s.detachRuntimeLocked()
	s.mu.Unlock()
	shutdownRuntime(rt)
}

// Status returns a snapshot for the settings UI without waiting on shutdown.
func (s *Server) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Status{Running: s.running, Addr: s.addr, Err: s.lastErr}
}
