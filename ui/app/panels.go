package app

import (
	"github.com/go-gui-org/go-gui/gui"
)

// PanelKind identifies the right-side tool panels that share one end
// Sidebar slot next to the terminal (plus SFTP, which keeps its own
// cover/collapse layout but is mutually exclusive at the toggle level).
type PanelKind int

const (
	PanelNone PanelKind = iota
	PanelPerf
	PanelTunnel
	PanelTransfer
	PanelCommands
	PanelDocker
	PanelSFTP
)

// rightToolPanelWidth is the shared width for commands / perf / tunnel /
// transfer / docker. Each panel package keeps the same constant; A→B
// switches follow this value (may jump if they diverge later).
const rightToolPanelWidth float32 = 360

// RightPanelWidth returns the Sidebar width for a tool panel kind.
func RightPanelWidth(kind PanelKind) float32 {
	switch kind {
	case PanelPerf, PanelTunnel, PanelTransfer, PanelCommands, PanelDocker:
		return rightToolPanelWidth
	default:
		return rightToolPanelWidth
	}
}

// ActiveRightPanel reports which right tool is open for the tab, or
// PanelNone. At most one is open (including SFTP).
func ActiveRightPanel(tab *Tab) PanelKind {
	if tab == nil {
		return PanelNone
	}
	switch {
	case tab.SFTPOpen:
		return PanelSFTP
	case tab.PerfOpen:
		return PanelPerf
	case tab.TunnelOpen:
		return PanelTunnel
	case tab.TransferOpen:
		return PanelTransfer
	case tab.CommandsOpen:
		return PanelCommands
	case tab.DockerOpen:
		return PanelDocker
	default:
		return PanelNone
	}
}

// ActiveToolSidebar reports the kind shown in the end-side tool
// Sidebar. SFTP is excluded — it uses cover/collapse layouts instead.
func ActiveToolSidebar(tab *Tab) PanelKind {
	k := ActiveRightPanel(tab)
	if k == PanelSFTP {
		return PanelNone
	}
	return k
}

func closeToolPanels(tab *Tab) {
	if tab == nil {
		return
	}
	tab.PerfOpen = false
	tab.TunnelOpen = false
	tab.TransferOpen = false
	tab.CommandsOpen = false
	tab.DockerOpen = false
}

// closeOtherRightPanels closes every right tool except the one about to
// open. SFTP goes through CloseSFTP so exclusivity restores terminal
// focus after placeSFTPFocus may have stolen it.
func (c *Controller) closeOtherRightPanels(w *gui.Window, tabID string, tab *Tab) {
	if tab == nil {
		return
	}
	if tab.SFTPOpen {
		c.CloseSFTP(w, tabID)
	}
	closeToolPanels(tab)
}

// TogglePanel flips one side panel for a tab. Opening a panel closes
// whichever of the others was open, including SFTP. Closing the perf
// panel only hides it; the background poller keeps sampling until DropPerf.
//
// Perf/tunnel/transfer/docker require a connected SSH session. Commands
// is available for any connected session protocol.
func (c *Controller) TogglePanel(w *gui.Window, tabID string, kind PanelKind) {
	st := gui.State[State](w)
	tab := st.TabByID(tabID)
	if tab == nil || tab.Kind != TabSession || tab.SessID == "" {
		return
	}
	if kind == PanelNone || kind == PanelSFTP {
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
		c.closeOtherRightPanels(w, tabID, tab)
		tab.PerfOpen = true
		tab.LastRightTool = PanelPerf
		c.StartPerf(w, tab.SessID)
	case PanelTunnel:
		if tab.TunnelOpen {
			tab.TunnelOpen = false
			return
		}
		c.closeOtherRightPanels(w, tabID, tab)
		tab.TunnelOpen = true
		tab.LastRightTool = PanelTunnel
		if tab.BookmarkID != "" {
			c.refreshTunnelRules(w, tab.BookmarkID)
		}
	case PanelTransfer:
		if tab.TransferOpen {
			tab.TransferOpen = false
			return
		}
		c.closeOtherRightPanels(w, tabID, tab)
		tab.TransferOpen = true
		tab.LastRightTool = PanelTransfer
		c.refreshTransfers(w, tab.SessID)
	case PanelCommands:
		if tab.CommandsOpen {
			tab.CommandsOpen = false
			return
		}
		c.closeOtherRightPanels(w, tabID, tab)
		tab.CommandsOpen = true
		tab.LastRightTool = PanelCommands
		c.RefreshCommandsLibrary()
	case PanelDocker:
		if tab.DockerOpen {
			tab.DockerOpen = false
			return
		}
		c.closeOtherRightPanels(w, tabID, tab)
		tab.DockerOpen = true
		tab.LastRightTool = PanelDocker
		c.RefreshDocker(w, tab.SessID)
	}
}
