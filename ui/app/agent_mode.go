package app

import (
	"strings"

	"github.com/go-gui-org/go-gui/gui"
	"go.uber.org/zap"

	"github.com/ilaziness/vela/internal/ai"
)

const (
	// AgentModeAsk is the query-focused assistant mode.
	AgentModeAsk = ai.ModeAsk
	// AgentModeAgent is the full tool set.
	AgentModeAgent = ai.ModeAgent
)

// AgentAskAllowsTool reports whether a pending tool approval may be
// approved while Ask mode is selected.
func (c *Controller) AgentAskAllowsTool(name string) bool {
	var snap ai.CatalogSnapshot
	if svc := c.agentService(); svc != nil {
		snap = svc.CatalogSnapshot()
	}
	return ai.AskAllowsTool(name, snap)
}

// restoreAgentMode loads the shared preference into this window. Opening
// the sidebar is the restore point so every window shares the last choice.
func (c *Controller) restoreAgentMode(st *State) {
	if st == nil {
		return
	}
	if c == nil || c.store == nil {
		if st.AgentMode == "" {
			st.AgentMode = ai.ModeAsk
		}
		return
	}
	st.AgentMode = c.store.AgentMode()
}

// agentModeInteractive is the click/shortcut gate shared with the attach
// button: service ready (AI enabled) and not generating.
func (c *Controller) agentModeInteractive(st *State) bool {
	if c == nil || st == nil || !c.AgentServiceReady() {
		return false
	}
	return st.AgentChat == nil || !st.AgentChat.Running
}

// AgentSetMode switches Ask/Agent and persists it. Draft, attachments,
// and the transcript are left alone. A no-op while generating or when
// the service is not ready.
func (c *Controller) AgentSetMode(w *gui.Window, mode string) {
	if c == nil || w == nil {
		return
	}
	st := gui.State[State](w)
	if !c.agentModeInteractive(st) {
		return
	}
	next := ai.NormalizeMode(mode)
	if ai.NormalizeMode(st.AgentMode) == next {
		return
	}
	st.AgentMode = next
	if c.store != nil {
		if err := c.store.SetAgentMode(next); err != nil && c.logger != nil {
			c.logger.Warn("persist agent mode", zap.Error(err))
		}
	}
	if c.logger != nil {
		c.logger.Debug("agent mode set", zap.String("mode", next))
	}
}

// AgentToggleMode flips Ask/Agent. It is the shortcut action and only
// runs when the composer gate is open.
func (c *Controller) AgentToggleMode(w *gui.Window) {
	if !c.AgentModeShortcutActive(w) {
		return
	}
	st := gui.State[State](w)
	next := ai.ModeAsk
	if ai.NormalizeMode(st.AgentMode) == ai.ModeAsk {
		next = ai.ModeAgent
	}
	c.AgentSetMode(w, next)
}

// AgentModeShortcutActive reports whether ai.mode.toggle may fire.
// The chord is ignored unless the sidebar is open, the composer (or a
// child) has focus, AI is enabled, and a generation is not running.
// A false result must not consume the key, so the terminal keeps it.
func (c *Controller) AgentModeShortcutActive(w *gui.Window) bool {
	if c == nil || w == nil || c.IdleLocked() {
		return false
	}
	st := gui.State[State](w)
	if !st.AgentOpen || !c.agentModeInteractive(st) {
		return false
	}
	return FocusInAgentComposer(w)
}

// FocusInAgentComposer reports whether focus is on the composer row or the
// draft field under it. The mode shortcut and the composer frame's focus
// border share it.
func FocusInAgentComposer(w *gui.Window) bool {
	focus := w.FocusID()
	if focus == "" {
		return false
	}
	for _, leaf := range []string{"agent-composer-row", "agent-composer"} {
		for _, id := range w.ResolveID(leaf) {
			if focus == id || strings.HasPrefix(focus, id+gui.IDSep) {
				return true
			}
		}
	}
	return false
}
