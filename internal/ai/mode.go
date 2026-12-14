package ai

import "strings"

const (
	// ModeAsk is the read-only assistant mode. The tool registry must
	// match: prompt text alone is not the gate.
	ModeAsk = "ask"
	// ModeAgent is the full tool set (current production behavior).
	ModeAgent = "agent"
)

// NormalizeMode maps empty or unknown values to agent so an upgrade
// keeps today's capabilities. Only the exact ask token (any case) is ask.
func NormalizeMode(mode string) string {
	if strings.EqualFold(strings.TrimSpace(mode), ModeAsk) {
		return ModeAsk
	}
	return ModeAgent
}

// IsAskMode reports whether mode is the read-only ask gate.
func IsAskMode(mode string) bool {
	return NormalizeMode(mode) == ModeAsk
}

// skillsMounted reports whether this run should install the Skills
// middleware (and its use_skill tool). Ask never mounts it.
func skillsMounted(mode string, snap CatalogSnapshot) bool {
	return !IsAskMode(mode) && len(snap.Skills) > 0
}
