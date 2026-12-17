package app

import (
	"io"
	"testing"
	"time"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-term/term"
	"go.uber.org/zap"

	"github.com/ilaziness/vela/internal/ssh"
	"github.com/ilaziness/vela/internal/termio"
)

// noopTermStream is a closed Stream so NewWithStream can build a Term
// for focus assertions without a live PTY.
type noopTermStream struct{}

func (noopTermStream) Read([]byte) (int, error)        { return 0, io.EOF }
func (noopTermStream) Write(p []byte) (int, error)     { return len(p), nil }
func (noopTermStream) Resize(int, int, int, int) error { return nil }
func (noopTermStream) Close() error                    { return nil }
func (noopTermStream) PID() int                        { return 0 }

func sshSessionTab() Tab {
	return Tab{
		ID: "t1", Kind: TabSession, Title: "box",
		SessID: "s1", Status: TabStatusConnected, Protocol: termio.ProtocolSSH,
	}
}

func serialSessionTab() Tab {
	return Tab{
		ID: "t1", Kind: TabSession, Title: "COM1",
		SessID: "s1", Status: TabStatusConnected, Protocol: termio.ProtocolSerial,
	}
}

// settleToolSwitch advances the A→B switch delay so the pending panel
// has opened. Tests call it after a toggle that replaces another panel.
func settleToolSwitch(w *gui.Window) {
	w.TestStep(400 * time.Millisecond)
	_ = w.TestRender(nil)
}

// The side panels share the stage width, so opening one must close the
// others (including SFTP); toggling the open one closes it.
func TestTogglePanelExclusive(t *testing.T) {
	st := &State{
		ActiveTab: "t1",
		Tabs:      []Tab{sshSessionTab()},
		SFTP:      map[string]*SFTPState{},
	}
	w := newTestWindow(t, st)
	c := &Controller{logger: zap.NewNop(), sshMgr: ssh.NewManager(zap.NewNop(), "", nil, nil)}
	defer c.DropPerf("s1")

	c.TogglePanel(w, "t1", PanelTunnel)
	tab := st.TabByID("t1")
	if !tab.TunnelOpen || tab.PerfOpen || tab.TransferOpen || tab.CommandsOpen || tab.DockerOpen || tab.SFTPOpen {
		t.Fatalf("after tunnel: %+v", *tab)
	}

	// Opening perf closes tunnel.
	c.TogglePanel(w, "t1", PanelPerf)
	settleToolSwitch(w)
	tab = st.TabByID("t1")
	if !tab.PerfOpen || tab.TunnelOpen || tab.TransferOpen || tab.CommandsOpen || tab.DockerOpen || tab.SFTPOpen {
		t.Fatalf("after perf: %+v", *tab)
	}

	// Opening transfer closes perf and tunnel stays closed.
	c.TogglePanel(w, "t1", PanelTransfer)
	settleToolSwitch(w)
	tab = st.TabByID("t1")
	if tab.PerfOpen || tab.TunnelOpen || !tab.TransferOpen || tab.CommandsOpen || tab.DockerOpen || tab.SFTPOpen {
		t.Fatalf("after transfer: %+v", *tab)
	}

	// Opening docker closes transfer.
	c.TogglePanel(w, "t1", PanelDocker)
	settleToolSwitch(w)
	tab = st.TabByID("t1")
	if tab.PerfOpen || tab.TunnelOpen || tab.TransferOpen || tab.CommandsOpen || !tab.DockerOpen || tab.SFTPOpen {
		t.Fatalf("after docker: %+v", *tab)
	}

	// Opening commands closes docker.
	c.TogglePanel(w, "t1", PanelCommands)
	settleToolSwitch(w)
	tab = st.TabByID("t1")
	if tab.PerfOpen || tab.TunnelOpen || tab.TransferOpen || !tab.CommandsOpen || tab.DockerOpen || tab.SFTPOpen {
		t.Fatalf("after commands: %+v", *tab)
	}

	// Opening SFTP closes commands.
	c.OpenSFTP(w, "t1")
	settleToolSwitch(w)
	tab = st.TabByID("t1")
	if !tab.SFTPOpen || tab.PerfOpen || tab.TunnelOpen || tab.TransferOpen || tab.CommandsOpen || tab.DockerOpen {
		t.Fatalf("after sftp: %+v", *tab)
	}
	if ActiveRightPanel(tab) != PanelSFTP {
		t.Fatalf("ActiveRightPanel=%v want PanelSFTP", ActiveRightPanel(tab))
	}
	if ActiveToolSidebar(tab) != PanelNone {
		t.Fatalf("ActiveToolSidebar=%v want PanelNone while SFTP open", ActiveToolSidebar(tab))
	}

	// Opening tunnel closes SFTP.
	c.TogglePanel(w, "t1", PanelTunnel)
	settleToolSwitch(w)
	tab = st.TabByID("t1")
	if tab.SFTPOpen || !tab.TunnelOpen || tab.PerfOpen || tab.TransferOpen || tab.CommandsOpen || tab.DockerOpen {
		t.Fatalf("after tunnel from sftp: %+v", *tab)
	}

	// Toggling the open panel closes it.
	c.TogglePanel(w, "t1", PanelTunnel)
	if tab = st.TabByID("t1"); tab.CommandsOpen || tab.TransferOpen || tab.PerfOpen || tab.TunnelOpen || tab.DockerOpen || tab.SFTPOpen {
		t.Fatalf("after tunnel close: %+v", *tab)
	}
}

// An A→B switch collapses the open panel first: nothing is open during
// the delay, and the incoming panel opens once it elapses.
func TestTogglePanelSwitchSequenced(t *testing.T) {
	st := &State{
		ActiveTab: "t1",
		Tabs:      []Tab{sshSessionTab()},
	}
	w := newTestWindow(t, st)
	c := &Controller{logger: zap.NewNop(), sshMgr: ssh.NewManager(zap.NewNop(), "", nil, nil)}
	defer c.DropPerf("s1")

	c.TogglePanel(w, "t1", PanelCommands)
	if tab := st.TabByID("t1"); !tab.CommandsOpen {
		t.Fatal("expected commands open")
	}

	c.TogglePanel(w, "t1", PanelTunnel)
	tab := st.TabByID("t1")
	if tab.CommandsOpen || tab.TunnelOpen {
		t.Fatalf("mid-switch both panels state: %+v", *tab)
	}
	if tab.PendingTool != PanelTunnel {
		t.Fatalf("PendingTool=%v want PanelTunnel", tab.PendingTool)
	}

	settleToolSwitch(w)
	tab = st.TabByID("t1")
	if !tab.TunnelOpen || tab.CommandsOpen || tab.PendingTool != PanelNone {
		t.Fatalf("after switch: %+v", *tab)
	}
}

// Clicking the pending panel again cancels the switch instead of
// reopening it.
func TestTogglePanelSwitchCancelled(t *testing.T) {
	st := &State{
		ActiveTab: "t1",
		Tabs:      []Tab{sshSessionTab()},
	}
	w := newTestWindow(t, st)
	c := &Controller{logger: zap.NewNop(), sshMgr: ssh.NewManager(zap.NewNop(), "", nil, nil)}
	defer c.DropPerf("s1")

	c.TogglePanel(w, "t1", PanelCommands)
	c.TogglePanel(w, "t1", PanelTunnel)
	c.TogglePanel(w, "t1", PanelTunnel) // cancel

	settleToolSwitch(w)
	if tab := st.TabByID("t1"); tab.TunnelOpen || tab.CommandsOpen || tab.PendingTool != PanelNone {
		t.Fatalf("cancelled switch still opened: %+v", *tab)
	}
}

// Closing the perf panel (or switching to another side panel) must keep
// the background poller alive so hist stays fresh for the next open.
func TestTogglePanelKeepsPerfPolling(t *testing.T) {
	st := &State{
		ActiveTab: "t1",
		Tabs:      []Tab{sshSessionTab()},
	}
	w := newTestWindow(t, st)
	c := &Controller{logger: zap.NewNop(), sshMgr: ssh.NewManager(zap.NewNop(), "", nil, nil)}
	defer c.DropPerf("s1")

	c.TogglePanel(w, "t1", PanelPerf)
	tab := st.TabByID("t1")
	if !tab.PerfOpen {
		t.Fatal("expected perf panel open")
	}
	c.mu.Lock()
	pm := c.perf["s1"]
	c.mu.Unlock()
	if pm == nil {
		t.Fatal("expected perfMon after StartPerf")
	}
	pm.mu.Lock()
	running := pm.stop != nil
	pm.mu.Unlock()
	if !running {
		t.Fatal("expected poller running while panel open")
	}

	// Switch to transfer: panel closes, poller must keep running.
	c.TogglePanel(w, "t1", PanelTransfer)
	settleToolSwitch(w)
	tab = st.TabByID("t1")
	if tab.PerfOpen || !tab.TransferOpen {
		t.Fatalf("after transfer: PerfOpen=%v TransferOpen=%v", tab.PerfOpen, tab.TransferOpen)
	}
	pm.mu.Lock()
	running = pm.stop != nil
	pm.mu.Unlock()
	if !running {
		t.Fatal("expected poller to keep running after panel close")
	}

	// Toggle perf closed via its own button also leaves the poller up.
	c.TogglePanel(w, "t1", PanelPerf) // opens again
	c.TogglePanel(w, "t1", PanelPerf) // closes
	tab = st.TabByID("t1")
	if tab.PerfOpen {
		t.Fatal("expected perf panel closed")
	}
	pm.mu.Lock()
	running = pm.stop != nil
	pm.mu.Unlock()
	if !running {
		t.Fatal("expected poller to keep running after toggle-close")
	}
}

func TestTogglePanelRejectsNonSession(t *testing.T) {
	st := &State{
		ActiveTab: "t1",
		Tabs: []Tab{
			{ID: "t1", Kind: TabConnect, Status: TabStatusIdle},
			{ID: "t2", Kind: TabSession, SessID: "", Status: TabStatusIdle},
		},
	}
	w := newTestWindow(t, st)
	c := &Controller{logger: zap.NewNop()}

	c.TogglePanel(w, "t1", PanelTunnel)
	c.TogglePanel(w, "t2", PanelTunnel)
	c.TogglePanel(w, "t1", PanelDocker)
	c.TogglePanel(w, "t2", PanelDocker)
	c.TogglePanel(w, "t1", PanelCommands)
	c.TogglePanel(w, "t2", PanelCommands)
	for _, tab := range st.Tabs {
		if tab.PerfOpen || tab.TunnelOpen || tab.TransferOpen || tab.CommandsOpen || tab.DockerOpen || tab.SFTPOpen {
			t.Fatalf("panel opened on ineligible tab: %+v", tab)
		}
	}
}

// Serial sessions may open the commands panel but not SSH-only panels.
func TestTogglePanelCommandsOnSerial(t *testing.T) {
	st := &State{
		ActiveTab: "t1",
		Tabs:      []Tab{serialSessionTab()},
	}
	w := newTestWindow(t, st)
	c := &Controller{logger: zap.NewNop()}

	c.TogglePanel(w, "t1", PanelPerf)
	c.TogglePanel(w, "t1", PanelTunnel)
	c.TogglePanel(w, "t1", PanelTransfer)
	c.TogglePanel(w, "t1", PanelDocker)
	tab := st.TabByID("t1")
	if tab.PerfOpen || tab.TunnelOpen || tab.TransferOpen || tab.DockerOpen {
		t.Fatalf("SSH panels opened on serial: %+v", *tab)
	}

	c.TogglePanel(w, "t1", PanelCommands)
	tab = st.TabByID("t1")
	if !tab.CommandsOpen {
		t.Fatal("expected commands panel open on serial session")
	}
	c.TogglePanel(w, "t1", PanelCommands)
	if tab = st.TabByID("t1"); tab.CommandsOpen {
		t.Fatal("expected commands panel closed after toggle")
	}
}

// Opening SFTP while it is already mounted (the panel's retry button)
// must not take the A→B switch path: there is no slide to sequence, so
// it opens at once instead of waiting out the switch delay.
func TestOpenSFTPAlreadyOpenSkipsSwitchDelay(t *testing.T) {
	st := &State{
		ActiveTab: "t1",
		Tabs:      []Tab{sshSessionTab()},
		SFTP:      map[string]*SFTPState{},
	}
	w := newTestWindow(t, st)
	c := &Controller{logger: zap.NewNop(), sshMgr: ssh.NewManager(zap.NewNop(), "", nil, nil)}
	defer c.DropPerf("s1")

	c.OpenSFTP(w, "t1")
	tab := st.TabByID("t1")
	if !tab.SFTPOpen {
		t.Fatal("expected SFTP open")
	}

	// Re-open without advancing any animation: it must already be open
	// again, with no pending switch queued.
	c.OpenSFTP(w, "t1")
	tab = st.TabByID("t1")
	if !tab.SFTPOpen {
		t.Fatal("re-open left SFTP closed")
	}
	if tab.PendingTool != PanelNone {
		t.Fatalf("re-open queued a pending switch: %v", tab.PendingTool)
	}
	if w.HasAnimation(toolSwitchAnimID("t1")) {
		t.Fatal("re-open armed the switch delay timer")
	}
}

// Opening a tool while SFTP is open must CloseSFTP (not only clear
// SFTPOpen) so placeSFTPFocus's stolen keyboard returns to the term.
func TestTogglePanelFromSFTPRefocusesTerm(t *testing.T) {
	st := &State{
		ActiveTab: "t1",
		Tabs:      []Tab{sshSessionTab()},
		SFTP:      map[string]*SFTPState{},
	}
	w := newTestWindow(t, st)
	tm, err := term.NewWithStream(w, term.Cfg{NoWindowHandler: true}, noopTermStream{})
	if err != nil {
		t.Fatalf("NewWithStream: %v", err)
	}
	defer func() { _ = tm.Close() }()

	c := &Controller{
		logger: zap.NewNop(),
		sshMgr: ssh.NewManager(zap.NewNop(), "", nil, nil),
		terms:  map[string]*term.Term{"s1": tm},
		win:    w,
	}
	defer c.DropPerf("s1")

	c.OpenSFTP(w, "t1")
	tab := st.TabByID("t1")
	if tab == nil || !tab.SFTPOpen {
		t.Fatal("expected SFTP open before tool exclusivity")
	}
	if got := w.FocusID(); got != SFTPPanelID {
		t.Fatalf("after OpenSFTP FocusID=%q want %q", got, SFTPPanelID)
	}

	c.TogglePanel(w, "t1", PanelTunnel)
	settleToolSwitch(w)
	tab = st.TabByID("t1")
	if tab.SFTPOpen || !tab.TunnelOpen {
		t.Fatalf("after tunnel from sftp: SFTPOpen=%v TunnelOpen=%v", tab.SFTPOpen, tab.TunnelOpen)
	}

	// SetFocused queues SetFocus; advance one frame so the term reclaims
	// the keyboard after exclusivity closed SFTP.
	w.SetView(func(*gui.Window) gui.View {
		return tm.View(w)
	})
	w.TestStep(0)
	if got := w.FocusID(); got != tm.FocusID() {
		t.Fatalf("after exclusivity FocusID=%q want term %q", got, tm.FocusID())
	}
}
