package app

import (
	"time"

	"github.com/go-gui-org/go-gui/gui"
)

// SidebarSlideDuration is the go-gui Sidebar open/close tween used by
// the shell for both side slots. The tool-switch delay derives from it,
// so an A→B swap collapses and expands at the same speed as a single
// toggle instead of using a hand-tuned duration.
const SidebarSlideDuration = 260 * time.Millisecond

// toolSwitchDelay is how long the outgoing panel keeps the slot before
// the incoming one opens. It is most of a slide, so the panel is nearly
// collapsed when the next one starts expanding — a continuous
// collapse-then-expand rather than a content swap or a dead gap.
const toolSwitchDelay = SidebarSlideDuration * 3 / 4

func toolSwitchAnimID(tabID string) string {
	return "tool-sidebar-switch-" + tabID
}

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

// openToolPanel shows one tool panel immediately (no animation
// sequencing). LastRightTool follows so the Sidebar keeps content
// identity across the next close slide.
func (c *Controller) openToolPanel(w *gui.Window, tab *Tab, kind PanelKind) {
	if tab == nil {
		return
	}
	tab.PendingTool = PanelNone
	w.AnimationRemove(toolSwitchAnimID(tab.ID))
	switch kind {
	case PanelPerf:
		tab.PerfOpen = true
		tab.LastRightTool = PanelPerf
		c.StartPerf(w, tab.SessID)
	case PanelTunnel:
		tab.TunnelOpen = true
		tab.LastRightTool = PanelTunnel
		if tab.BookmarkID != "" {
			c.refreshTunnelRules(w, tab.BookmarkID)
		}
	case PanelTransfer:
		tab.TransferOpen = true
		tab.LastRightTool = PanelTransfer
		c.refreshTransfers(w, tab.SessID)
	case PanelCommands:
		tab.CommandsOpen = true
		tab.LastRightTool = PanelCommands
		c.RefreshCommandsLibrary()
	case PanelDocker:
		tab.DockerOpen = true
		tab.LastRightTool = PanelDocker
		c.RefreshDocker(w, tab.SessID)
	}
}

// isToolOpen reports whether kind is the tool panel currently open.
// PanelSFTP is excluded by every caller, and ActiveRightPanel ranks
// SFTP first, so comparing it directly keeps the two in step.
func isToolOpen(tab *Tab, kind PanelKind) bool {
	return tab != nil && ActiveRightPanel(tab) == kind
}

// afterToolSlideOut runs open once the outgoing panel has finished
// sliding out. PendingTool records which kind waits so a repeat click
// can cancel it, and so a callback that arrives after the tab changed
// or the panel was closed again is dropped.
func (c *Controller) afterToolSlideOut(w *gui.Window, tabID string, kind PanelKind, open func(*gui.Window, *Tab)) {
	tab := gui.State[State](w).TabByID(tabID)
	if tab == nil {
		return
	}
	tab.PendingTool = kind
	w.AnimationAdd(&gui.Animate{
		AnimID: toolSwitchAnimID(tabID),
		Delay:  toolSwitchDelay,
		Callback: func(_ *gui.Animate, win *gui.Window) {
			t := gui.State[State](win).TabByID(tabID)
			if t == nil || t.PendingTool != kind {
				return
			}
			t.PendingTool = PanelNone
			open(win, t)
		},
	})
}

// switchToolPanel runs the A→B case: the open panel slides out first,
// then the requested one opens, so the Sidebar collapses and expands
// instead of swapping content in place.
func (c *Controller) switchToolPanel(w *gui.Window, tabID string, tab *Tab, kind PanelKind) {
	c.closeOtherRightPanels(w, tabID, tab)
	c.afterToolSlideOut(w, tabID, kind, func(win *gui.Window, t *Tab) {
		c.openToolPanel(win, t, kind)
	})
}

// TogglePanel flips one side panel for a tab. Opening a panel closes
// whichever of the others was open, including SFTP; when another tool
// was already showing, the switch is sequenced (collapse then expand).
// Closing the perf panel only hides it; the background poller keeps
// sampling until DropPerf.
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
	// A click on the panel that is still waiting to open cancels the
	// switch instead of queueing it again.
	if tab.PendingTool == kind {
		tab.PendingTool = PanelNone
		w.AnimationRemove(toolSwitchAnimID(tabID))
		return
	}
	if isToolOpen(tab, kind) {
		tab.PendingTool = PanelNone
		w.AnimationRemove(toolSwitchAnimID(tabID))
		closeToolPanels(tab)
		return
	}
	// Another tool (or SFTP) owns the slot: let it slide out first.
	if ActiveRightPanel(tab) != PanelNone {
		c.switchToolPanel(w, tabID, tab, kind)
		return
	}
	c.openToolPanel(w, tab, kind)
}
