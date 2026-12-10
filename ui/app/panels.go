package app

import (
	"github.com/go-gui-org/go-gui/gui"
)

// PanelKind identifies the right-side panels that share the stage
// width next to the terminal. At most one is open per tab: the SFTP
// panel is not one of them because it stacks over the stage instead
// of squeezing it.
type PanelKind int

const (
	PanelPerf PanelKind = iota
	PanelTunnel
	PanelTransfer
	PanelCommands
	PanelDocker
)

// TogglePanel flips one side panel for a tab. Opening a panel closes
// whichever of the others was open. Closing the perf panel only hides
// it; the background poller keeps sampling until DropPerf.
//
// Perf/tunnel/transfer/docker require a connected SSH session. Commands
// is available for any connected session protocol.
func (c *Controller) TogglePanel(w *gui.Window, tabID string, kind PanelKind) {
	st := gui.State[State](w)
	tab := st.TabByID(tabID)
	if tab == nil || tab.Kind != TabSession || tab.SessID == "" {
		return
	}
	if kind == PanelCommands {
		// any connected session protocol
	} else if !SSHHostControls(tab) {
		return
	}
	switch kind {
	case PanelPerf:
		if tab.PerfOpen {
			tab.PerfOpen = false
			return
		}
		tab.PerfOpen = true
		tab.TunnelOpen = false
		tab.TransferOpen = false
		tab.CommandsOpen = false
		tab.DockerOpen = false
		c.StartPerf(w, tab.SessID)
	case PanelTunnel:
		if tab.TunnelOpen {
			tab.TunnelOpen = false
			return
		}
		tab.TunnelOpen = true
		tab.PerfOpen = false
		tab.TransferOpen = false
		tab.CommandsOpen = false
		tab.DockerOpen = false
		if tab.BookmarkID != "" {
			c.refreshTunnelRules(w, tab.BookmarkID)
		}
	case PanelTransfer:
		if tab.TransferOpen {
			tab.TransferOpen = false
			return
		}
		tab.TransferOpen = true
		tab.PerfOpen = false
		tab.TunnelOpen = false
		tab.CommandsOpen = false
		tab.DockerOpen = false
		c.refreshTransfers(w, tab.SessID)
	case PanelCommands:
		if tab.CommandsOpen {
			tab.CommandsOpen = false
			return
		}
		tab.CommandsOpen = true
		tab.PerfOpen = false
		tab.TunnelOpen = false
		tab.TransferOpen = false
		tab.DockerOpen = false
		c.RefreshCommandsLibrary()
	case PanelDocker:
		if tab.DockerOpen {
			tab.DockerOpen = false
			return
		}
		tab.DockerOpen = true
		tab.PerfOpen = false
		tab.TunnelOpen = false
		tab.TransferOpen = false
		tab.CommandsOpen = false
		c.RefreshDocker(w, tab.SessID)
	}
}
