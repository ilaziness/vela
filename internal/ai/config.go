package ai

import (
	"strings"

	"github.com/firebase/genkit/go/plugins/ollama"
	"github.com/openai/openai-go"
	"google.golang.org/genai"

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

// Config AI配置（配置文件与引擎共用）
type Config struct {
	Enabled         bool             `json:"enabled" toml:"enabled"`
	Provider        Provider         `json:"provider" toml:"provider"`
	Model           string           `json:"model" toml:"model"`
	APIKey          string           `json:"api_key,omitempty" toml:"api_key,omitempty"`
	APIKeyEncrypted string           `json:"api_key_encrypted,omitempty" toml:"api_key_encrypted,omitempty"`
	Endpoint        string           `json:"endpoint" toml:"endpoint"`
	Temperature     float64          `json:"temperature" toml:"temperature"`
	MaxTokens       int              `json:"max_tokens" toml:"max_tokens"`
	EchoSSHCommands bool             `json:"echo_ssh_commands" toml:"echo_ssh_commands"`
	MaxAgentTurns   int              `json:"max_agent_turns" toml:"max_agent_turns"`
	Filesystem      FileSystemConfig `json:"filesystem" toml:"filesystem"`
	WebSearch       WebSearchConfig  `json:"web_search" toml:"web_search"`
	MCPServer       MCPServerConfig  `json:"mcp_server" toml:"mcp_server"`
}

// NeedsVault reports whether applying this config decrypts a stored API key.
func (c *Config) NeedsVault() bool {
	if c == nil || !c.Enabled {
		return false
	}
	if c.Provider.NeedsAPIKey() && strings.TrimSpace(c.APIKeyEncrypted) != "" {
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

// isOpenAIReasoningModel reports models that use the Responses/completions
// reasoning API shape (o-series / gpt-5), where MaxTokens is rejected.
func isOpenAIReasoningModel(model string) bool {
	m := strings.ToLower(strings.TrimSpace(model))
	m = strings.TrimPrefix(m, "openai/")
	switch {
	case strings.HasPrefix(m, "o1"),
		strings.HasPrefix(m, "o3"),
		strings.HasPrefix(m, "o4"),
		strings.HasPrefix(m, "gpt-5"):
		return true
	default:
		return false
	}
}

// ollamaThinkOption returns a Think setting only for models that support it.
// Non-thinking models (e.g. llama3.2) reject think:true with HTTP 400.
func ollamaThinkOption(model string) *ollama.ThinkOption {
	m := strings.ToLower(strings.TrimSpace(model))
	base, _, _ := strings.Cut(m, ":")
	switch {
	case strings.Contains(base, "gpt-oss"):
		return ollama.ThinkEffort("medium")
	case strings.Contains(base, "deepseek-r1"),
		strings.HasPrefix(base, "qwq"),
		strings.HasPrefix(base, "magistral"):
		return ollama.ThinkEnabled(true)
	default:
		return nil
	}
}

// isGoogleThinkingModel reports Gemini models that accept ThinkingConfig.
// Older models (1.5 / 2.0 / flash-lite class) reject includeThoughts.
func isGoogleThinkingModel(model string) bool {
	m := strings.ToLower(strings.TrimSpace(model))
	m = strings.TrimPrefix(m, "googleai/")
	m = strings.TrimPrefix(m, "google/")
	switch {
	case strings.Contains(m, "gemini-2.5"),
		strings.Contains(m, "gemini-3"),
		strings.Contains(m, "thinking"):
		return true
	default:
		return false
	}
}

// buildGenConfig 构建各供应商的原生配置结构
func (c *Config) buildGenConfig() any {
	switch c.Provider {
	case ProviderOllama:
		cfg := &ollama.GenerateContentConfig{
			Think: ollamaThinkOption(c.Model),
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
		// o-series / gpt-5 reject temperature and max_tokens; use MaxCompletionTokens.
		// ReasoningEffort is official OpenAI only — many openai_compatible gateways reject it.
		if isOpenAIReasoningModel(c.Model) {
			if c.Provider == ProviderOpenAI {
				cfg.ReasoningEffort = openai.ReasoningEffortMedium
			}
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
		if isGoogleThinkingModel(c.Model) {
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
