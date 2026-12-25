package agent

import (
	"context"

	"go.uber.org/zap"

	"github.com/ilaziness/vela/internal/ai"
	"github.com/ilaziness/vela/internal/mcpserver"
	"github.com/ilaziness/vela/internal/usererr"
)

// AddMCPChangeListener registers fn to run after MCP runtime or saved
// enablement changes. The returned function unregisters it.
func (s *Service) AddMCPChangeListener(fn func()) func() {
	if fn == nil {
		return func() {}
	}
	s.mcpListenerMu.Lock()
	if s.mcpListeners == nil {
		s.mcpListeners = make(map[uint64]func())
	}
	s.mcpListenerSeq++
	id := s.mcpListenerSeq
	s.mcpListeners[id] = fn
	s.mcpListenerMu.Unlock()
	return func() {
		s.mcpListenerMu.Lock()
		delete(s.mcpListeners, id)
		s.mcpListenerMu.Unlock()
	}
}

func (s *Service) notifyMCPChange() {
	s.mcpListenerMu.Lock()
	listeners := make([]func(), 0, len(s.mcpListeners))
	for _, fn := range s.mcpListeners {
		listeners = append(listeners, fn)
	}
	s.mcpListenerMu.Unlock()
	for _, fn := range listeners {
		fn()
	}
}

func (s *Service) warnMCP(msg string, err error) {
	if s.logger != nil && err != nil {
		s.logger.Warn(msg, zap.Error(err))
	}
}

// ensureMCPServer lazily builds the MCP server runtime.
func (s *Service) ensureMCPServer() *mcpserver.Server {
	s.mcpSrvMu.Lock()
	defer s.mcpSrvMu.Unlock()
	if s.mcpSrv == nil {
		s.mcpSrv = mcpserver.New(mcpserver.Deps{
			Logger:         s.logger,
			Bookmarks:      s.bookmarks,
			SSH:            s.sshMgr,
			Hub:            s.hub,
			GlobalProxy:    s.globalProxyFn,
			Keys:           s.keys,
			Screen:         s.screenFn,
			OnStatusChange: s.notifyMCPChange,
		})
	}
	return s.mcpSrv
}

// SyncMCPServer reconciles the built-in MCP server with the saved AI config.
// It never blocks callers for long: listen failures are recorded in Status.
func (s *Service) SyncMCPServer() {
	err := s.syncMCPServer()
	s.warnMCP("mcp server start failed", err)
	s.notifyMCPChange()
}

func (s *Service) syncMCPServer() error {
	s.mcpOpMu.Lock()
	defer s.mcpOpMu.Unlock()

	cfg := ai.MCPServerConfig{}
	if s.store != nil {
		cfg = s.store.Config.AI.MCPServer
	}
	cfg.AccessKey = ""
	cfg.Normalize()
	return s.ensureMCPServer().Start(context.Background(), cfg)
}

// WithMCPConfigLock runs fn while holding the MCP lifecycle lock. Settings
// saves use it so AI config writes cannot interleave with a rail start/stop.
func (s *Service) WithMCPConfigLock(fn func() error) error {
	s.mcpOpMu.Lock()
	defer s.mcpOpMu.Unlock()
	return fn()
}

// SetBuiltinMCPServerEnabled persists the built-in server's enabled flag and
// applies the runtime change as one serialized operation. A failed start
// leaves the saved config untouched; a failed stop-save leaves the running
// listener untouched.
func (s *Service) SetBuiltinMCPServerEnabled(enabled bool) error {
	err := s.setMCPServerEnabled(enabled)
	s.notifyMCPChange()
	return err
}

func (s *Service) setMCPServerEnabled(enabled bool) error {
	s.mcpOpMu.Lock()
	defer s.mcpOpMu.Unlock()

	if s.store == nil || s.store.Config == nil {
		return usererr.Coded("mcp.config_unavailable", "MCP server configuration is unavailable")
	}
	prev := s.store.Config.AI.MCPServer
	next := prev
	next.AccessKey = ""
	next.Normalize()
	srv := s.ensureMCPServer()

	if !enabled {
		next.Enabled = false
		if prev.Enabled {
			s.store.Config.AI.MCPServer = next
			if err := s.store.Save(); err != nil {
				s.store.Config.AI.MCPServer = prev
				s.warnMCP("mcp server config save failed", err)
				return usererr.Wrap(err, "mcp.server_save_failed", "Failed to save MCP server settings: %s")
			}
		}
		if err := srv.Start(context.Background(), next); err != nil {
			s.warnMCP("mcp server stop failed", err)
			return usererr.Wrap(err, "mcp.server_stop_failed", "Failed to stop MCP server: %s")
		}
		return nil
	}

	next.Enabled = true
	wasRunning := srv.Status().Running
	if err := srv.Start(context.Background(), next); err != nil {
		s.warnMCP("mcp server start failed", err)
		return usererr.Wrap(err, "mcp.server_start_failed", "Failed to start MCP server: %s")
	}
	needsSave := prev.Enabled != next.Enabled || prev.Port != next.Port
	if !needsSave {
		return nil
	}
	s.store.Config.AI.MCPServer = next
	if err := s.store.Save(); err != nil {
		s.store.Config.AI.MCPServer = prev
		if !wasRunning {
			srv.Stop()
		}
		s.warnMCP("mcp server config save failed", err)
		return usererr.Wrap(err, "mcp.server_save_failed", "Failed to save MCP server settings: %s")
	}
	return nil
}

// MCPServerStatus reports the MCP server runtime state for the settings UI.
func (s *Service) MCPServerStatus() mcpserver.Status {
	s.mcpSrvMu.Lock()
	srv := s.mcpSrv
	s.mcpSrvMu.Unlock()
	if srv == nil {
		return mcpserver.Status{}
	}
	return srv.Status()
}

// stopMCPServer shuts the MCP server down (app shutdown path).
func (s *Service) stopMCPServer() {
	s.mcpSrvMu.Lock()
	srv := s.mcpSrv
	s.mcpSrvMu.Unlock()
	if srv != nil {
		srv.Stop()
	}
}
