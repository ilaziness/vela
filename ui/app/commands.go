package app

import (
	"strings"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-term/term"

	"github.com/ilaziness/vela/internal/command"
)

// SetCommands injects the command library service during bootstrap.
func (c *Controller) SetCommands(s *command.Service) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.commands = s
}

// CommandsSnapshot returns the last library loaded for the side panel.
// RefreshCommandsLibrary replaces it; render paths must not call
// Service.All every frame (it hits SQLite for user commands).
func (c *Controller) CommandsSnapshot() map[string][]command.Info {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cmdLib
}

// RefreshCommandsLibrary reloads the side-panel snapshot from the
// command service. Called when the commands panel opens.
func (c *Controller) RefreshCommandsLibrary() {
	c.mu.Lock()
	svc := c.commands
	c.mu.Unlock()
	var all map[string][]command.Info
	if svc != nil {
		all = svc.All()
	}
	c.mu.Lock()
	c.cmdLib = all
	c.mu.Unlock()
}

// InsertCommand types cmd into the tab's live terminal without a
// trailing Enter so the user can edit and submit. Multi-line commands
// use paste input so intermediate newlines are not executed as Enter.
func (c *Controller) InsertCommand(w *gui.Window, tabID, cmd string) {
	if cmd == "" {
		return
	}
	st := gui.State[State](w)
	tab := st.TabByID(tabID)
	if tab == nil || tab.Kind != TabSession || tab.SessID == "" {
		return
	}
	tm := c.TermFor(tab.SessID)
	if tm == nil {
		return
	}
	payload, kind := insertCommandPayload(cmd)
	tm.SendInput(payload, kind)
	// Tree selection steals focus; put keystrokes (Enter) back on the term.
	c.focusActiveTerm(st)
}

// insertCommandPayload chooses how to inject a library command: typed
// keys for a single line, paste for multi-line. Never appends CR/LF.
func insertCommandPayload(cmd string) ([]byte, term.InputKind) {
	if strings.ContainsAny(cmd, "\r\n") {
		return []byte(cmd), term.InputPaste
	}
	return []byte(cmd), term.InputKey
}
