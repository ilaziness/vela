package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"go.uber.org/zap"

	"github.com/ilaziness/vela/internal/ai"
)

const LocalStateFileName = "local-state.toml"

const (
	DefaultWindowWidth  = 1600
	DefaultWindowHeight = 900
	minWindowWidth      = 400
	minWindowHeight     = 400
)

// LocalState is machine-local UI state (not synced).
type LocalState struct {
	Window           WindowGeometry `toml:"window"`
	LastDialogDir    string         `toml:"last_dialog_dir,omitempty"`
	LastSftpLocalDir string         `toml:"last_sftp_local_dir,omitempty"`
	// AI holds app-wide assistant UI preferences. The TOML key is ai.agent_mode.
	AI AILocal `toml:"ai,omitempty"`
}

// AILocal is the assistant section of local-state.toml.
type AILocal struct {
	AgentMode          string `toml:"agent_mode,omitempty"`
	SelectedProviderID string `toml:"selected_provider_id,omitempty"`
	// AgentDockWidth is the assistant sidebar width in whole pixels as
	// last dragged by the user. Zero means never resized.
	AgentDockWidth int `toml:"agent_dock_width,omitempty"`
}

// WindowGeometry is main-window size/maximised flag.
type WindowGeometry struct {
	Width     int  `toml:"width"`
	Height    int  `toml:"height"`
	Maximised bool `toml:"maximised"`
}

// EffectiveSize returns a usable width/height, falling back to defaults when invalid.
func (w WindowGeometry) EffectiveSize() (width, height int) {
	if w.Width < minWindowWidth || w.Height < minWindowHeight {
		return DefaultWindowWidth, DefaultWindowHeight
	}
	return w.Width, w.Height
}

func isExistingDir(path string) bool {
	if path == "" {
		return false
	}
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

// Window returns the in-memory main-window geometry (may be zero if never saved).
func (s *Store) Window() WindowGeometry {
	s.localMu.Lock()
	defer s.localMu.Unlock()
	return s.local.Window
}

// LastDialogDir returns the remembered native-dialog directory if it still exists.
func (s *Store) LastDialogDir() string {
	s.localMu.Lock()
	dir := s.local.LastDialogDir
	s.localMu.Unlock()
	if isExistingDir(dir) {
		return dir
	}
	return ""
}

// LastSftpLocalDir returns the remembered local SFTP browse directory if it still exists.
func (s *Store) LastSftpLocalDir() string {
	s.localMu.Lock()
	dir := s.local.LastSftpLocalDir
	s.localMu.Unlock()
	if isExistingDir(dir) {
		return dir
	}
	return ""
}

// LoadLocalState reads local-state.toml from the user data directory.
func (s *Store) LoadLocalState() {
	path := filepath.Join(s.Config.General.UserDataDir, LocalStateFileName)
	s.localMu.Lock()
	s.localStateFile = path
	s.localMu.Unlock()

	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			s.logger.Debug("load local state skipped", zap.Error(err))
		}
		return
	}
	var st LocalState
	if err := toml.Unmarshal(data, &st); err != nil {
		s.logger.Error("unmarshal local state failed", zap.Error(err))
		return
	}
	s.localMu.Lock()
	s.local = st
	s.localMu.Unlock()
}

func (s *Store) writeLocalStateLocked() error {
	path := s.localStateFile
	if path == "" {
		path = filepath.Join(s.Config.General.UserDataDir, LocalStateFileName)
		s.localStateFile = path
	}
	data, err := toml.Marshal(&s.local)
	if err != nil {
		return fmt.Errorf("marshal local state: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("create local state dir: %w", err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		return fmt.Errorf("write local state: %w", err)
	}
	return nil
}

// SaveWindow updates window geometry and writes local-state.toml.
func (s *Store) SaveWindow(st WindowGeometry) error {
	s.localMu.Lock()
	defer s.localMu.Unlock()
	if st.Maximised && (st.Width <= 0 || st.Height <= 0) {
		st.Width = s.local.Window.Width
		st.Height = s.local.Window.Height
	}
	if !st.Maximised && (st.Width <= 0 || st.Height <= 0) {
		return fmt.Errorf("window size invalid: %dx%d", st.Width, st.Height)
	}
	s.local.Window = st
	return s.writeLocalStateLocked()
}

// SetLastDialogDir persists a native-dialog directory when it exists.
func (s *Store) SetLastDialogDir(dir string) error {
	if !isExistingDir(dir) {
		return nil
	}
	s.localMu.Lock()
	defer s.localMu.Unlock()
	if s.local.LastDialogDir == dir {
		return nil
	}
	s.local.LastDialogDir = dir
	return s.writeLocalStateLocked()
}

// RememberDialogPath stores the directory of a picked path, using the
// parent when the selection is a file (or no longer exists).
func (s *Store) RememberDialogPath(selected string) {
	if selected == "" {
		return
	}
	dir := selected
	if st, err := os.Stat(selected); err != nil || !st.IsDir() {
		dir = filepath.Dir(selected)
	}
	if err := s.SetLastDialogDir(dir); err != nil {
		s.logger.Warn("persist dialog dir failed", zap.Error(err))
	}
}

// AgentMode returns the shared Ask/Agent preference. Empty or unknown
// values are ask (no preference defaults to Ask).
func (s *Store) AgentMode() string {
	s.localMu.Lock()
	mode := s.local.AI.AgentMode
	s.localMu.Unlock()
	return ai.NormalizeMode(mode)
}

// SetAgentMode persists the shared Ask/Agent preference. Ask is the
// default, so writing ask over an empty value is a no-op.
func (s *Store) SetAgentMode(mode string) error {
	mode = ai.NormalizeMode(mode)
	s.localMu.Lock()
	defer s.localMu.Unlock()
	if ai.NormalizeMode(s.local.AI.AgentMode) == mode {
		return nil
	}
	s.local.AI.AgentMode = mode
	return s.writeLocalStateLocked()
}

// AgentProviderID returns the last selected AI provider ID from local-state.toml.
func (s *Store) AgentProviderID() string {
	s.localMu.Lock()
	id := s.local.AI.SelectedProviderID
	s.localMu.Unlock()
	return strings.TrimSpace(id)
}

// SetAgentProviderID persists the last selected AI provider ID to local-state.toml.
func (s *Store) SetAgentProviderID(id string) error {
	id = strings.TrimSpace(id)
	s.localMu.Lock()
	defer s.localMu.Unlock()
	if strings.TrimSpace(s.local.AI.SelectedProviderID) == id {
		return nil
	}
	s.local.AI.SelectedProviderID = id
	return s.writeLocalStateLocked()
}

// AgentDockWidth returns the remembered assistant sidebar width in pixels.
// Zero means the user never resized it.
func (s *Store) AgentDockWidth() int {
	s.localMu.Lock()
	defer s.localMu.Unlock()
	return s.local.AI.AgentDockWidth
}

// SetAgentDockWidth persists the assistant sidebar width in pixels.
func (s *Store) SetAgentDockWidth(width int) error {
	if width <= 0 {
		return nil
	}
	s.localMu.Lock()
	defer s.localMu.Unlock()
	if s.local.AI.AgentDockWidth == width {
		return nil
	}
	s.local.AI.AgentDockWidth = width
	return s.writeLocalStateLocked()
}

// SetLastSftpLocalDir persists the local SFTP browse directory when it exists.
func (s *Store) SetLastSftpLocalDir(dir string) error {
	if !isExistingDir(dir) {
		return nil
	}
	s.localMu.Lock()
	defer s.localMu.Unlock()
	if s.local.LastSftpLocalDir == dir {
		return nil
	}
	s.local.LastSftpLocalDir = dir
	return s.writeLocalStateLocked()
}
