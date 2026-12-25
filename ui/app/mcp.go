package app

import (
	"time"

	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/ui/errtext"
)

// MCPServerRunning reports the live built-in MCP listener state for the icon rail.
func (c *Controller) MCPServerRunning() bool {
	svc := c.agentService()
	return svc != nil && svc.MCPServerStatus().Running
}

// MCPToggleBusy reports whether a rail-triggered start/stop is in flight.
func (c *Controller) MCPToggleBusy() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.mcpBusy
}

func (c *Controller) invalidateMCPUI() {
	if w := c.Window(); w != nil {
		w.QueueCommand(func(win *gui.Window) { win.InvalidateLayout() })
	}
}

// ToggleMCPServer starts or stops the built-in MCP server from the icon rail.
// The lifecycle runs off the UI thread; failures surface as a toast and leave
// the icon reflecting the real runtime state.
func (c *Controller) ToggleMCPServer(w *gui.Window) {
	if w == nil {
		w = c.Window()
	}
	if w == nil {
		return
	}
	svc := c.agentService()
	if svc == nil {
		return
	}

	c.mu.Lock()
	if c.mcpBusy {
		c.mu.Unlock()
		return
	}
	c.mcpBusy = true
	c.mu.Unlock()
	w.InvalidateLayout()

	enable := !svc.MCPServerStatus().Running
	go func() {
		err := svc.SetBuiltinMCPServerEnabled(enable)
		w.QueueCommand(func(win *gui.Window) {
			c.mu.Lock()
			c.mcpBusy = false
			c.mu.Unlock()
			if err != nil {
				win.Toast(gui.ToastCfg{
					Body:     errtext.Text(err),
					Severity: gui.ToastError,
					Duration: 4 * time.Second,
				})
			}
			win.InvalidateLayout()
		})
	}()
}
