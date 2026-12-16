package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	stdsync "sync"

	"github.com/pelletier/go-toml/v2"
	"go.uber.org/zap"

	"github.com/ilaziness/vela/internal/ai"
	"github.com/ilaziness/vela/internal/sync"
	"github.com/ilaziness/vela/internal/system"
	"github.com/ilaziness/vela/internal/usererr"
)

const FileName = "config.toml"

const (
	defaultGeneralTheme  = "dark"
	defaultTerminalTheme = "Default"
)

type Config struct {
	General     GeneralConfig     `toml:"general"`
	Terminal    TerminalConfig    `toml:"terminal"`
	SSH         SSHConfig         `toml:"ssh"`
	Sync        sync.SyncConfig   `toml:"sync"`
	AI          ai.Config         `toml:"ai"`
	Keybindings map[string]string `toml:"keybindings"` // action -> logical; overrides only
}

type GeneralConfig struct {
	UserDataDir     string `toml:"user_data_dir"`
	Theme           string `toml:"theme"`
	Language        string `toml:"language"`
	IdleLock        bool   `toml:"idle_lock"`
	IdleLockMinutes int    `toml:"idle_lock_minutes"`
	Frameless       bool   `toml:"frameless"`
	AutoCheckUpdate bool   `toml:"auto_check_update"`
	Font            string `toml:"font"`
	FontSize        int    `toml:"font_size"`
}

const (
	MinIdleLockMinutes     = 1
	MaxIdleLockMinutes     = 60
	DefaultIdleLockMinutes = 15
)

// IdleLockTimeoutOK reports whether minutes is in the allowed range when idle lock is on.
func IdleLockTimeoutOK(minutes int) bool {
	return minutes >= MinIdleLockMinutes && minutes <= MaxIdleLockMinutes
}

type TerminalConfig struct {
	Theme       string `toml:"theme" json:"theme"`
	Font        string `toml:"font" json:"fontFamily"`    // empty = platform monospace
	FontSize    int    `toml:"font_size" json:"fontSize"` // <=0 or >72 = 14
	Scrollback  int    `toml:"scrollback" json:"scrollback"`
	CursorStyle string `toml:"cursor_style" json:"cursorStyle"`
	CursorBlink bool   `toml:"cursor_blink" json:"cursorBlink"`
	CursorLock  bool   `toml:"cursor_lock" json:"cursorLock"`
	// RecordDir is the default save directory for session recordings
	// (.gtr files). RecordInput controls whether recordings include
	// keystrokes and pastes (off by default — they may contain passwords).
	// Both are consumed by the manual record controls, not term.Cfg.
	RecordDir   string `toml:"record_dir" json:"recordDir"`
	RecordInput bool   `toml:"record_input" json:"recordInput"`
}

const (
	defaultTerminalScrollback = 5000
	minTerminalScrollback     = 100
	maxTerminalScrollback     = 100000
)

// SSHConfig holds global SSH client options (keepalive interval/count, dial timeout, dial proxy).
type SSHConfig struct {
	ServerAliveInterval int    `toml:"server_alive_interval" json:"serverAliveInterval"`
	ServerAliveCountMax int    `toml:"server_alive_count_max" json:"serverAliveCountMax"`
	DialTimeoutSec      int    `toml:"dial_timeout_sec" json:"dialTimeoutSec"`
	ProxyType           string `toml:"proxy_type" json:"proxyType"`
	ProxyHost           string `toml:"proxy_host" json:"proxyHost"`
	ProxyPort           int    `toml:"proxy_port" json:"proxyPort"`
	ProxyUser           string `toml:"proxy_user" json:"proxyUser"`
	ProxyPassword       string `toml:"proxy_password" json:"proxyPassword"`
}

type AppConfig struct {
	General GeneralConfig `toml:"general"`
}

type Store struct {
	Config         *Config
	appConfig      *AppConfig
	userConfigFile string
	appConfigFile  string
	localStateFile string
	local          LocalState
	localMu        stdsync.Mutex
	logger         *zap.Logger
}

func Default() *Config {
	execDir := system.GetExecutableDir()
	return &Config{
		General: GeneralConfig{
			UserDataDir:     filepath.Join(execDir, "data"),
			Theme:           defaultGeneralTheme,
			AutoCheckUpdate: true,
			FontSize:        14,
		},
		Terminal: TerminalConfig{
			Theme:       defaultTerminalTheme,
			FontSize:    14,
			Scrollback:  defaultTerminalScrollback,
			CursorStyle: "block",
		},
		SSH: SSHConfig{
			ServerAliveInterval: 30,
			ServerAliveCountMax: 3,
			DialTimeoutSec:      30,
		},
	}
}

// Normalize clamps the UI font size and strips characters that would break CSS.
// An empty font keeps the system stack.
func (c *GeneralConfig) Normalize() {
	c.Theme = strings.TrimSpace(c.Theme)
	if c.Theme == "" {
		c.Theme = defaultGeneralTheme
	}
	c.Font = sanitizeUIFont(c.Font)
	if c.FontSize < 8 || c.FontSize > 72 {
		c.FontSize = 14
	}
}

func sanitizeUIFont(font string) string {
	font = strings.TrimSpace(font)
	if font == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(font))
	for _, r := range font {
		switch r {
		case ';', '{', '}', '<', '>', '\\', '"', '\'':
			continue
		default:
			if r < 0x20 {
				continue
			}
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

// Normalize clamps terminal display options to sane values.
func (c *TerminalConfig) Normalize() {
	def := Default().Terminal
	if c.FontSize < 1 || c.FontSize > 72 {
		c.FontSize = def.FontSize
	}
	switch {
	case c.Scrollback <= 0:
		c.Scrollback = def.Scrollback
	case c.Scrollback < minTerminalScrollback:
		c.Scrollback = minTerminalScrollback
	case c.Scrollback > maxTerminalScrollback:
		c.Scrollback = maxTerminalScrollback
	}
	c.Font = sanitizeUIFont(c.Font)
	c.Theme = strings.TrimSpace(c.Theme)
	if c.Theme == "" {
		c.Theme = defaultTerminalTheme
	}
	c.CursorStyle = strings.ToLower(strings.TrimSpace(c.CursorStyle))
	switch c.CursorStyle {
	case "block", "underline", "bar":
	default:
		c.CursorStyle = def.CursorStyle
	}
	c.RecordDir = strings.TrimSpace(c.RecordDir)
}

// Normalize fills invalid/missing fields with defaults after loading from disk.
func (c *SSHConfig) Normalize() {
	def := Default().SSH
	if *c == (SSHConfig{}) {
		*c = def
		return
	}
	if c.DialTimeoutSec <= 0 {
		c.DialTimeoutSec = def.DialTimeoutSec
	}
	if c.ServerAliveCountMax <= 0 {
		c.ServerAliveCountMax = def.ServerAliveCountMax
	}
	if c.ServerAliveInterval < 0 {
		c.ServerAliveInterval = 0
	}
	switch strings.ToLower(strings.TrimSpace(c.ProxyType)) {
	case "", "http", "socks5":
		c.ProxyType = strings.ToLower(strings.TrimSpace(c.ProxyType))
	default:
		c.ProxyType = ""
	}
	if c.ProxyPort < 0 {
		c.ProxyPort = 0
	}
}

// ValidateProxy returns an error when a dial proxy is enabled but misconfigured.
func (c *SSHConfig) ValidateProxy() error {
	if strings.TrimSpace(c.ProxyType) == "" {
		return nil
	}
	typ := strings.ToLower(strings.TrimSpace(c.ProxyType))
	if typ != "http" && typ != "socks5" {
		return usererr.Coded("proxy.unsupported_type", "Unsupported proxy type: %s", c.ProxyType)
	}
	if strings.TrimSpace(c.ProxyHost) == "" {
		return usererr.Coded("proxy.host_required", "Proxy host is required")
	}
	if c.ProxyPort < 1 || c.ProxyPort > 65535 {
		return usererr.Coded("proxy.port_range", "Proxy port must be between 1 and 65535")
	}
	return nil
}

func Load(logger *zap.Logger) (*Store, error) {
	execDir := system.GetExecutableDir()
	appConfigPath := filepath.Join(execDir, FileName)
	defaultConfig := Default()

	appConfig := &AppConfig{General: defaultConfig.General}
	if data, err := os.ReadFile(appConfigPath); err == nil {
		_ = toml.Unmarshal(data, appConfig)
	} else if os.IsNotExist(err) {
		if data, err := toml.Marshal(appConfig); err == nil {
			_ = os.WriteFile(appConfigPath, data, 0600)
		}
	}

	userDataDir := appConfig.General.UserDataDir
	if userDataDir == "" {
		userDataDir = defaultConfig.General.UserDataDir
	}
	if err := os.MkdirAll(userDataDir, 0755); err != nil {
		return nil, fmt.Errorf("create user data dir: %w", err)
	}

	userConfigPath := filepath.Join(userDataDir, FileName)
	finalConfig := defaultConfig
	finalConfig.General.UserDataDir = userDataDir

	aiMigrated := false
	if data, err := os.ReadFile(userConfigPath); err == nil {
		if err = toml.Unmarshal(data, finalConfig); err != nil {
			logger.Error("unmarshal user config failed", zap.Error(err))
		}
		finalConfig.SSH.Normalize()
		aiMigrated = finalConfig.AI.Normalize()
	} else if os.IsNotExist(err) {
		if data, err := toml.Marshal(finalConfig); err == nil {
			_ = os.WriteFile(userConfigPath, data, 0600)
		}
	}

	finalConfig.General.Normalize()
	finalConfig.Terminal.Normalize()

	logger.Debug("config loaded", zap.String("appConfigPath", appConfigPath), zap.String("userConfigPath", userConfigPath))

	store := &Store{
		Config:         finalConfig,
		appConfig:      appConfig,
		userConfigFile: userConfigPath,
		appConfigFile:  appConfigPath,
		localStateFile: filepath.Join(userDataDir, LocalStateFileName),
		logger:         logger,
	}
	if aiMigrated {
		if err := store.Save(); err != nil {
			logger.Warn("save migrated ai config failed", zap.Error(err))
		}
	}
	store.LoadLocalState()
	return store, nil
}

func (s *Store) UserDataDir() string {
	return s.Config.General.UserDataDir
}

func (s *Store) Save() error {
	if s.logger == nil {
		s.logger = zap.NewNop()
	}
	if s.userConfigFile == "" {
		return nil
	}
	s.logger.Debug("save config to file", zap.String("path", s.userConfigFile))
	data, err := toml.Marshal(s.Config)
	if err != nil {
		s.logger.Error("save config to file failed", zap.Error(err))
		return fmt.Errorf("marshal config failed: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(s.userConfigFile), 0755); err != nil {
		s.logger.Error("create user config dir failed", zap.Error(err))
		return fmt.Errorf("create user config dir failed: %w", err)
	}
	if err := os.WriteFile(s.userConfigFile, data, 0600); err != nil {
		s.logger.Error("save config to file failed", zap.Error(err))
		return fmt.Errorf("write user config file failed: %w", err)
	}
	return nil
}

func (s *Store) SaveAppConfig() error {
	data, err := toml.Marshal(s.appConfig)
	if err != nil {
		return err
	}
	return os.WriteFile(s.appConfigFile, data, 0600)
}

func (s *Store) ApplyUserDataDir(dir string) error {
	if dir == s.Config.General.UserDataDir {
		return nil
	}
	s.appConfig = &AppConfig{General: GeneralConfig{UserDataDir: dir}}
	if err := s.SaveAppConfig(); err != nil {
		return fmt.Errorf("write app config file failed: %w", err)
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create user data dir failed: %w", err)
	}
	s.userConfigFile = filepath.Join(dir, FileName)
	s.localMu.Lock()
	s.localStateFile = filepath.Join(dir, LocalStateFileName)
	s.localMu.Unlock()
	s.Config.General.UserDataDir = dir
	return nil
}
