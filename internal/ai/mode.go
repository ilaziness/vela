package ai

import (
	"strings"

	"github.com/firebase/genkit/go/plugins/middleware"

	"github.com/ilaziness/vela/internal/ai/tool"
)

const (
	// ModeAsk is the query-focused assistant mode. The tool registry must
	// match: prompt text alone is not the gate for writes/plan/non-readonly MCP.
	ModeAsk = "ask"
	// ModeAgent is the full tool set (current production behavior).
	ModeAgent = "agent"
)

// NormalizeMode maps empty or unknown values to ask (the product
// default with no preference). Only the exact agent token (any case)
// is agent; everything else, including "", is ask.
func NormalizeMode(mode string) string {
	if strings.EqualFold(strings.TrimSpace(mode), ModeAgent) {
		return ModeAgent
	}
	return ModeAsk
}

// IsAskMode reports whether mode is the query-focused ask gate.
func IsAskMode(mode string) bool {
	return NormalizeMode(mode) == ModeAsk
}

// AskAllowsTool reports whether a tool name may run (and raise an
// approval card) under Ask. Builtins other than write/plan are always
// allowed; MCP names are denied only when listed in snap.MCPAskDenied.
func AskAllowsTool(name string, snap CatalogSnapshot) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	switch name {
	case tool.WriteLocalFile, tool.UpsertPlan:
		return false
	case tool.ReadLocalFile, tool.ListLocalDirectory, tool.WebSearch, tool.ReadTerminal,
		tool.RunSSHCommand, middleware.SkillToolName:
		return true
	default:
		return AskAllowsMCP(name, snap)
	}
}

// AskAllowsMCP reports whether an MCP tool may mount / approve under Ask.
// Names in MCPAskDenied (readOnlyHint=false, or every tool from a server
// whose hint probe failed) are denied; everything else is allowed.
func AskAllowsMCP(name string, snap CatalogSnapshot) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	_, denied := snap.MCPAskDenied[name]
	return !denied
}

// skillsMounted reports whether this run should install the Skills
// middleware (and its use_skill tool).
func skillsMounted(snap CatalogSnapshot) bool {
	return len(snap.Skills) > 0
}
