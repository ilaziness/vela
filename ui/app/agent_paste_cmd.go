package app

import (
	"strings"

	"github.com/go-gui-org/go-gui/gui"
	"go.uber.org/zap"

	"github.com/ilaziness/vela/internal/clipimg"
	keybindui "github.com/ilaziness/vela/ui/keybind"
)

const agentPasteImageCommandID = "agent:paste-image"

// InstallAgentPasteCommand registers a fixed Global Ctrl/Cmd+V handler that
// queues clipboard images into the AI composer. It is not part of the user
// keybind table. CanExecute is false when the clipboard has text so normal
// Input paste still works for mixed/text clips.
func InstallAgentPasteCommand(w *gui.Window, c *Controller) {
	if w == nil || c == nil {
		return
	}
	w.UnregisterCommand(agentPasteImageCommandID)
	sc, ok := keybindui.ShortcutFor("CmdOrCtrl+V")
	if !ok {
		return
	}
	// Empty Label keeps this out of the command palette; it is a focus-gated
	// composer hook, not a user-facing menu action.
	if err := w.RegisterCommand(gui.Command{
		ID:       agentPasteImageCommandID,
		Shortcut: sc,
		Global:   true,
		CanExecute: func(win *gui.Window) bool {
			return c.agentPasteImageCanExecute(win)
		},
		Execute: func(_ *gui.Event, win *gui.Window) {
			c.AgentPasteClipboardImage(win)
		},
	}); err != nil {
		c.logger.Warn("agent paste command register failed", zap.Error(err))
	}
}

func (c *Controller) agentPasteImageCanExecute(w *gui.Window) bool {
	if w == nil || c.IdleLocked() || !c.AgentServiceReady() {
		return false
	}
	st := gui.State[State](w)
	if !st.AgentOpen || st.AgentChat == nil || st.AgentChat.Running {
		return false
	}
	focused := false
	for _, id := range w.ResolveID("agent-composer") {
		if w.IsFocus(id) {
			focused = true
			break
		}
	}
	if !focused {
		return false
	}
	// Max-count is checked in Execute so the user still gets a toast.
	if strings.TrimSpace(w.GetClipboard()) != "" {
		return false
	}
	return clipimg.HasImage()
}
