package app

import (
	"strconv"
	"strings"
	"time"

	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/ui/errtext"
)

// dialKey is the reconnect/dial map key for a pane target. Form-style
// targets (pane < 0) normalize to pane 0 — resolvePaneTarget always
// lands the first free slot, which is 0 on a fresh/form tab.
func dialKey(target paneRef) string {
	pane := target.pane
	if pane < 0 {
		pane = 0
	}
	return paneKey(target.tabID, pane)
}

// parsePaneKey splits a dialKey / paneKey back into tab id and pane index.
func parsePaneKey(key string) (tabID string, pane int, ok bool) {
	i := strings.LastIndex(key, "#")
	if i <= 0 || i+1 >= len(key) {
		return "", 0, false
	}
	n, err := strconv.Atoi(key[i+1:])
	if err != nil {
		return "", 0, false
	}
	return key[:i], n, true
}

// beginDial bumps the generation for key and returns the new value.
// Completion callbacks must check dialMatches before attaching.
func (c *Controller) beginDial(key string) uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dialGen == nil {
		c.dialGen = make(map[string]uint64)
	}
	c.dialGen[key]++
	return c.dialGen[key]
}

// cancelDial invalidates any in-flight dial for key and drops a stored
// reconnect request. Closing a Connecting tab/pane calls this.
func (c *Controller) cancelDial(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dialGen == nil {
		c.dialGen = make(map[string]uint64)
	}
	c.dialGen[key]++
	delete(c.reconnect, key)
	delete(c.vaultWaiting, key)
}

// dialMatches reports whether gen is still the active dial for key.
func (c *Controller) dialMatches(key string, gen uint64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.dialGen[key] == gen
}

// toastDialErr shows a failure toast unless the user is already looking
// at a session pane that displays ConnErr. Connect-form failures always
// toast: the form has no in-pane error line.
func (c *Controller) toastDialErr(w *gui.Window, target paneRef, err error) {
	if w == nil || err == nil {
		return
	}
	st := gui.State[State](w)
	if target.tabID != "" && st.ActiveTab == target.tabID {
		if tab := st.TabByID(target.tabID); tab != nil && tab.Kind == TabSession {
			return
		}
	}
	w.Toast(gui.ToastCfg{
		Body:     errtext.Text(err),
		Severity: gui.ToastError,
		Duration: 4 * time.Second,
	})
}
