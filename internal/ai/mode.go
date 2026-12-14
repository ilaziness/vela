package ai

import (
	"strings"

	"github.com/ilaziness/vela/internal/ai/tool"
)

const (
	// ModeAsk is the read-only assistant mode. The tool registry must
	// match: prompt text alone is not the gate.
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

// IsAskMode reports whether mode is the read-only ask gate.
func IsAskMode(mode string) bool {
	return NormalizeMode(mode) == ModeAsk
}

// AskAllowsTool reports whether a tool name may run (and raise an
// approval card) under Ask. Names outside this set are Agent-only;
// historical write/SSH/plan/MCP cards stay read-only while Ask is on.
func AskAllowsTool(name string) bool {
	switch strings.TrimSpace(name) {
	case tool.ReadLocalFile, tool.ListLocalDirectory, tool.WebSearch, tool.ReadTerminal:
		return true
	default:
		return false
	}
}

// skillsMounted reports whether this run should install the Skills
// middleware (and its use_skill tool). Ask never mounts it.
func skillsMounted(mode string, snap CatalogSnapshot) bool {
	return !IsAskMode(mode) && len(snap.Skills) > 0
}
