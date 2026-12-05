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
		// Reasoning-shaped models reject temperature and max_tokens; use
		// MaxCompletionTokens (Genkit OpenAI plugin / Chat Completions).
		// Do not set ReasoningEffort: this agent sends tools, and GPT-5.3+ /
		// GPT-6 reject reasoning_effort + function tools on Chat Completions.
		if isOpenAIReasoningModel(c.Model) {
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
