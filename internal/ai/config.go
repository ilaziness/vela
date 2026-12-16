package ai

import (
	"strings"

	"github.com/firebase/genkit/go/plugins/ollama"
	"github.com/openai/openai-go"
	"google.golang.org/genai"

	"uuid"

	"github.com/ilaziness/vela/internal/ai/tool"
)

const (
	// DefaultMaxAgentTurns 单次请求中模型↔工具交互的最大轮次，超出后终止生成。
	DefaultMaxAgentTurns = 50
)

// FileSystemConfig gates local file tools via an allowlist.
type FileSystemConfig struct {
	AllowedDirs []string `json:"allowed_dirs" toml:"allowed_dirs"`
}

// WebSearchConfig stores the selected search provider and encrypted API key.
type WebSearchConfig struct {
	Provider        tool.SearchProvider `json:"provider" toml:"provider"`
	APIKey          string              `json:"api_key,omitempty" toml:"api_key,omitempty"`
	APIKeyEncrypted string              `json:"api_key_encrypted,omitempty" toml:"api_key_encrypted,omitempty"`
}

// DefaultMCPServerPort is the loopback port used when the MCP server is
// enabled without an explicit port.
const DefaultMCPServerPort = 18765

// MCPServerConfig controls the built-in MCP server exposed over streamable
// HTTP on 127.0.0.1. AccessKey is a plaintext draft field only — it is
// hashed into AccessKeyHash before persisting and must never be written
// to disk.
type MCPServerConfig struct {
	Enabled       bool   `json:"enabled" toml:"enabled"`
	Port          int    `json:"port" toml:"port"`
	AccessKey     string `json:"access_key,omitempty" toml:"-"`
	AccessKeyHash string `json:"access_key_hash,omitempty" toml:"access_key_hash,omitempty"`
}

// Normalize fills the default port and clamps the port into range.
func (c *MCPServerConfig) Normalize() {
	if c.Port <= 0 {
		c.Port = DefaultMCPServerPort
	}
	if c.Port > 65535 {
		c.Port = 65535
	}
}

// ProviderConfig 单个 AI 服务商配置。
type ProviderConfig struct {
	ID              string   `json:"id" toml:"id"`
	Provider        Provider `json:"provider" toml:"provider"`
	Model           string   `json:"model" toml:"model"`
	APIKey          string   `json:"api_key,omitempty" toml:"api_key,omitempty"`
	APIKeyEncrypted string   `json:"api_key_encrypted,omitempty" toml:"api_key_encrypted,omitempty"`
	Endpoint        string   `json:"endpoint,omitempty" toml:"endpoint,omitempty"`
}

// NeedsVault reports whether this provider requires decrypting a stored API key.
func (p ProviderConfig) NeedsVault() bool {
	return p.Provider.NeedsAPIKey() && strings.TrimSpace(p.APIKeyEncrypted) != ""
}

// Config AI配置（配置文件与引擎共用）
type Config struct {
	Enabled         bool             `json:"enabled" toml:"enabled"`
	Providers       []ProviderConfig `json:"providers,omitempty" toml:"providers,omitempty"`
	Provider        Provider         `json:"provider,omitempty" toml:"provider,omitempty"`
	Model           string           `json:"model,omitempty" toml:"model,omitempty"`
	APIKey          string           `json:"api_key,omitempty" toml:"api_key,omitempty"`
	APIKeyEncrypted string           `json:"api_key_encrypted,omitempty" toml:"api_key_encrypted,omitempty"`
	Endpoint        string           `json:"endpoint,omitempty" toml:"endpoint,omitempty"`
	Temperature     float64          `json:"temperature" toml:"temperature"`
	MaxTokens       int              `json:"max_tokens" toml:"max_tokens"`
	EchoSSHCommands bool             `json:"echo_ssh_commands" toml:"echo_ssh_commands"`
	MaxAgentTurns   int              `json:"max_agent_turns" toml:"max_agent_turns"`
	Filesystem      FileSystemConfig `json:"filesystem" toml:"filesystem"`
	WebSearch       WebSearchConfig  `json:"web_search" toml:"web_search"`
	MCPServer       MCPServerConfig  `json:"mcp_server" toml:"mcp_server"`
}

// Normalize 迁移旧版单服务商格式字段到 Providers，并确保每条记录具备唯一 ID。
// 若发生迁移或旧字段清理则返回 true，调用方应立即持久化配置以移除旧格式字段。
func (c *Config) Normalize() bool {
	if c == nil {
		return false
	}
	migrated := false
	hasLegacy := strings.TrimSpace(string(c.Provider)) != "" ||
		strings.TrimSpace(c.Model) != "" ||
		strings.TrimSpace(c.APIKey) != "" ||
		strings.TrimSpace(c.APIKeyEncrypted) != "" ||
		strings.TrimSpace(c.Endpoint) != ""
	if hasLegacy {
		if len(c.Providers) == 0 {
			prov := c.Provider
			if prov == "" {
				prov = ProviderOpenAI
			}
			c.Providers = []ProviderConfig{{
				ID:              uuid.New().String(),
				Provider:        prov,
				Model:           strings.TrimSpace(c.Model),
				APIKey:          c.APIKey,
				APIKeyEncrypted: c.APIKeyEncrypted,
				Endpoint:        strings.TrimSpace(c.Endpoint),
			}}
		}
		c.Provider = ""
		c.Model = ""
		c.APIKey = ""
		c.APIKeyEncrypted = ""
		c.Endpoint = ""
		migrated = true
	}
	for i := range c.Providers {
		if strings.TrimSpace(c.Providers[i].ID) == "" {
			c.Providers[i].ID = uuid.New().String()
			migrated = true
		}
	}
	return migrated
}

// ProviderByID 按 ID 查找已配置的服务商。
func (c *Config) ProviderByID(id string) (ProviderConfig, bool) {
	if c == nil || len(c.Providers) == 0 {
		return ProviderConfig{}, false
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return ProviderConfig{}, false
	}
	for _, p := range c.Providers {
		if p.ID == id {
			return p, true
		}
	}
	return ProviderConfig{}, false
}

// ResolveProvider 解析目标服务商；若未指定或不存在则回退为第一个可用服务商。
func (c *Config) ResolveProvider(id string) (ProviderConfig, bool) {
	if c == nil {
		return ProviderConfig{}, false
	}
	if p, ok := c.ProviderByID(id); ok {
		return p, true
	}
	if len(c.Providers) > 0 {
		return c.Providers[0], true
	}
	if strings.TrimSpace(string(c.Provider)) != "" || strings.TrimSpace(c.Model) != "" {
		return ProviderConfig{
			Provider:        c.Provider,
			Model:           c.Model,
			APIKey:          c.APIKey,
			APIKeyEncrypted: c.APIKeyEncrypted,
			Endpoint:        c.Endpoint,
		}, true
	}
	return ProviderConfig{}, false
}

// NeedsVaultForProvider reports whether activating the given provider decrypts a stored API key.
func (c *Config) NeedsVaultForProvider(id string) bool {
	if c == nil || !c.Enabled {
		return false
	}
	if p, ok := c.ResolveProvider(id); ok && p.NeedsVault() {
		return true
	}
	return strings.TrimSpace(c.WebSearch.APIKeyEncrypted) != ""
}

// NeedsVault reports whether applying this config decrypts a stored API key.
func (c *Config) NeedsVault() bool {
	if c == nil || !c.Enabled {
		return false
	}
	for _, p := range c.Providers {
		if p.NeedsVault() {
			return true
		}
	}
	if len(c.Providers) == 0 && c.Provider.NeedsAPIKey() && strings.TrimSpace(c.APIKeyEncrypted) != "" {
		return true
	}
	return strings.TrimSpace(c.WebSearch.APIKeyEncrypted) != ""
}

// EffectiveMaxAgentTurns 返回生效轮次：未配置或低于默认时用 DefaultMaxAgentTurns，允许配置更大值。
func (c *Config) EffectiveMaxAgentTurns() int {
	if c == nil || c.MaxAgentTurns < DefaultMaxAgentTurns {
		return DefaultMaxAgentTurns
	}
	return c.MaxAgentTurns
}

// EffectiveAllowedDirs returns existing absolute allowlist directories only.
func (c *Config) EffectiveAllowedDirs() []string {
	if c == nil {
		return nil
	}
	return tool.SanitizeAllowedDirs(c.Filesystem.AllowedDirs)
}

// isOpenAIReasoningModel reports models that reject max_tokens/temperature
// and need MaxCompletionTokens. Default is true (GPT-5+/GPT-6/o-series).
// gpt-4o/4.1 still use the legacy sampling fields.
func isOpenAIReasoningModel(model string) bool {
	m := strings.ToLower(strings.TrimSpace(model))
	m = strings.TrimPrefix(m, "openai/")
	if rest, ok := strings.CutPrefix(m, "ft:"); ok {
		m, _, _ = strings.Cut(rest, ":")
	}
	switch {
	case strings.Contains(m, "gpt-4"),
		strings.HasPrefix(m, "gpt-3"),
		strings.HasPrefix(m, "chatgpt-4"):
		return false
	default:
		return true
	}
}

// ollamaThinkOption enables think for current models. Legacy families that
// still 400 on think:true (llama3/4, qwen2.5, gemma2/3, …) are skipped.
// gpt-oss uses named effort levels instead of a boolean.
func ollamaThinkOption(model string) *ollama.ThinkOption {
	m := strings.ToLower(strings.TrimSpace(model))
	base, _, _ := strings.Cut(m, ":")
	if ollamaNoThinkModel(base) {
		return nil
	}
	if strings.Contains(base, "gpt-oss") {
		return ollama.ThinkEffort("medium")
	}
	return ollama.ThinkEnabled(true)
}

func ollamaNoThinkModel(base string) bool {
	switch {
	case strings.HasPrefix(base, "llama"),
		strings.HasPrefix(base, "qwen2"),
		strings.HasPrefix(base, "mistral"),
		strings.HasPrefix(base, "mixtral"),
		strings.HasPrefix(base, "phi"):
		return true
	case strings.HasPrefix(base, "gemma4"):
		return false
	case strings.HasPrefix(base, "gemma"):
		return true
	default:
		return false
	}
}

// isGoogleThinkingModel reports Gemini models that accept ThinkingConfig.
// Default is true (2.5 / 3 / 4). 1.5 and 2.0 reject includeThoughts.
func isGoogleThinkingModel(model string) bool {
	m := strings.ToLower(strings.TrimSpace(model))
	m = strings.TrimPrefix(m, "googleai/")
	m = strings.TrimPrefix(m, "google/")
	switch {
	case strings.Contains(m, "gemini-1."),
		strings.Contains(m, "gemini-2.0"):
		return false
	default:
		return true
	}
}

// buildGenConfig 构建各供应商的原生配置结构
func (c *Config) buildGenConfig() any {
	p, _ := c.ResolveProvider("")
	return c.buildGenConfigFor(p)
}

func (c *Config) buildGenConfigFor(p ProviderConfig) any {
	switch p.Provider {
	case ProviderOllama:
		cfg := &ollama.GenerateContentConfig{
			Think: ollamaThinkOption(p.Model),
		}
		// Temperature/MaxTokens 为 0 时不传，使用服务商默认值。
		if c.Temperature > 0 {
			cfg.Temperature = new(c.Temperature)
		}
		if c.MaxTokens > 0 {
			cfg.NumPredict = new(c.MaxTokens)
		}
		return cfg

	case ProviderOpenAI, ProviderOpenAICompatible:
		cfg := &openai.ChatCompletionNewParams{}
		// Reasoning-shaped models reject temperature and max_tokens; use
		// MaxCompletionTokens (Genkit OpenAI plugin / Chat Completions).
		// Do not set ReasoningEffort: this agent sends tools, and GPT-5.3+ /
		// GPT-6 reject reasoning_effort + function tools on Chat Completions.
		if isOpenAIReasoningModel(p.Model) {
			if c.MaxTokens > 0 {
				cfg.MaxCompletionTokens = openai.Int(int64(c.MaxTokens))
			}
			return cfg
		}
		if c.Temperature > 0 {
			cfg.Temperature = openai.Float(c.Temperature)
		}
		if c.MaxTokens > 0 {
			cfg.MaxTokens = openai.Int(int64(c.MaxTokens))
		}
		return cfg
	case ProviderGoogle:
		cfg := &genai.GenerateContentConfig{}
		if isGoogleThinkingModel(p.Model) {
			cfg.ThinkingConfig = &genai.ThinkingConfig{
				IncludeThoughts: true,
			}
		}
		if c.Temperature > 0 {
			cfg.Temperature = genai.Ptr(float32(c.Temperature))
		}
		if c.MaxTokens > 0 {
			cfg.MaxOutputTokens = int32(c.MaxTokens)
		}
		return cfg
	}
	return nil
}
