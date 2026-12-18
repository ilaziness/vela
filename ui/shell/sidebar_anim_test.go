package shell_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/internal/termio"
	"github.com/ilaziness/vela/ui/app"
	"github.com/ilaziness/vela/ui/shell"
)

// settleSidebarOpenEdge primes a Sidebar Open change then advances the
// tween. TestStep ticks running anims before FrameFn, so the edge must
// be committed on one frame before dt can move animFrac.
func settleSidebarOpenEdge(t *testing.T, w *gui.Window, dt time.Duration) *gui.Layout {
	t.Helper()
	w.TestStep(0)
	_ = w.TestRender(nil)
	w.TestStep(dt)
	return w.TestRender(nil)
}

// TestQuickConnectSidebarAlwaysMounted guards the always-mounted
// quick-connect Sidebar: Open true/false must keep the leaf ID and
// settle at Width 220 / 0 (EnsureDefaults clears SideVisible on the
// first frame, so open/close runs after that prime render).
func TestQuickConnectSidebarAlwaysMounted(t *testing.T) {
	i18n.SetLanguage("en")
	st := &app.State{}
	w := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  1000,
		Height: 700,
		State:  st,
	})
	view := func(win *gui.Window) gui.View {
		return shell.Root(win, &app.Controller{}, shell.Chrome{})
	}

	closed := w.TestRender(view)
	sb := mustShape(t, w, closed, "quick-connect-sidebar")
	if sb.Width > geomEps {
		t.Fatalf("closed quick-connect-sidebar width=%.1f want ~0", sb.Width)
	}

	st.SideVisible = true
	st.ActiveNav = "quick-connect"
	open := settleSidebarOpenEdge(t, w, 400*time.Millisecond)
	sb = mustShape(t, w, open, "quick-connect-sidebar")
	if absDiff(sb.Width, 220) > geomEps {
		t.Fatalf("open quick-connect-sidebar width=%.1f want 220", sb.Width)
	}
	png := filepath.Join(t.TempDir(), "qc-sidebar-open.png")
	if err := soft.RenderToPNG(w, 2, png); err != nil {
		t.Fatal(err)
	}

	st.SideVisible = false
	closedAgain := settleSidebarOpenEdge(t, w, 400*time.Millisecond)
	sb = mustShape(t, w, closedAgain, "quick-connect-sidebar")
	if sb.Width > geomEps {
		t.Fatalf("re-closed quick-connect-sidebar width=%.1f want ~0", sb.Width)
	}
}

// TestQuickConnectVRuleTracksSidebar ensures the panel content keeps
// its design width inside the sliding slot: the divider rides with the
// content and the slot clips it, rather than the content reflowing
// every frame as the width animates.
func TestQuickConnectVRuleTracksSidebar(t *testing.T) {
	i18n.SetLanguage("en")
	st := &app.State{}
	w := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  1000,
		Height: 700,
		State:  st,
	})
	view := func(win *gui.Window) gui.View {
		return shell.Root(win, &app.Controller{}, shell.Chrome{})
	}
	_ = w.TestRender(view)
	st.SideVisible = true
	st.ActiveNav = "quick-connect"
	open := settleSidebarOpenEdge(t, w, 400*time.Millisecond)
	sb := mustShape(t, w, open, "quick-connect-sidebar")
	side := mustShape(t, w, open, "side-panel")
	// side-panel + inner vRule share the panel's design width, and the
	// content is pinned to the start edge so the divider sits at the
	// far side of it.
	if absDiff(side.Width, 220) > geomEps {
		t.Fatalf("side-panel width=%.1f want design width 220 (content must not reflow)",
			side.Width)
	}
	if absDiff(side.X, sb.X) > geomEps {
		t.Fatalf("side-panel x=%.1f want pinned to the panel start edge x=%.1f", side.X, sb.X)
	}
	if sb.Width > side.Width+geomEps {
		t.Fatalf("sidebar width=%.1f wider than its content %.1f", sb.Width, side.Width)
	}
}

// TestSessionToolSidebarAlwaysMounted guards the always-mounted
// session-tool Sidebar: Open true/false keeps the leaf ID and settles
// at RightPanelWidth / 0. LastRightTool keeps content identity while
// closed (tool-panel close-slide pattern).
func TestSessionToolSidebarAlwaysMounted(t *testing.T) {
	i18n.SetLanguage("en")
	st := &app.State{
		ActiveTab: "t1",
		Tabs: []app.Tab{{
			ID: "t1", Kind: app.TabSession, Title: "sess",
			SessID: "s1", Status: app.TabStatusConnected, Protocol: termio.ProtocolSSH,
			LastRightTool: app.PanelCommands,
			Panes: []app.Pane{{
				SessID: "s1", Status: app.TabStatusConnected, Protocol: termio.ProtocolSSH,
			}},
		}},
	}
	w := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  1100,
		Height: 700,
		State:  st,
	})
	view := func(win *gui.Window) gui.View {
		return shell.Root(win, &app.Controller{}, shell.Chrome{})
	}

	closed := w.TestRender(view)
	sb := mustShape(t, w, closed, "session-tool-sidebar")
	if sb.Width > geomEps {
		t.Fatalf("closed session-tool-sidebar width=%.1f want ~0", sb.Width)
	}

	st.Tabs[0].CommandsOpen = true
	open := settleSidebarOpenEdge(t, w, 400*time.Millisecond)
	sb = mustShape(t, w, open, "session-tool-sidebar")
	want := app.RightPanelWidth(app.PanelCommands)
	if absDiff(sb.Width, want) > geomEps {
		t.Fatalf("open session-tool-sidebar width=%.1f want %.1f", sb.Width, want)
	}
	png := filepath.Join(t.TempDir(), "tool-sidebar-open.png")
	if err := soft.RenderToPNG(w, 2, png); err != nil {
		t.Fatal(err)
	}

	st.Tabs[0].CommandsOpen = false
	closedAgain := settleSidebarOpenEdge(t, w, 400*time.Millisecond)
	sb = mustShape(t, w, closedAgain, "session-tool-sidebar")
	if sb.Width > geomEps {
		t.Fatalf("re-closed session-tool-sidebar width=%.1f want ~0", sb.Width)
	}
}

// TestAgentCloseKeepsContentDuringSlide checks AgentKeepContent mirrors
// LastRightTool: mid-close the panel content stays mounted while the
// dock's splitter ratio is still animating down.
func TestAgentCloseKeepsContentDuringSlide(t *testing.T) {
	i18n.SetLanguage("en")
	st := &app.State{AgentOpen: true, AgentKeepContent: true}
	w := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  1000,
		Height: 700,
		State:  st,
	})
	view := func(win *gui.Window) gui.View {
		return shell.Root(win, &app.Controller{}, shell.Chrome{})
	}
	// First frame reports the stage width; the second resolves the pixel
	// default into its share of the split.
	_ = w.TestRender(view)
	open := w.TestRender(nil)
	if _, ok := findID(open, "agent-panel"); !ok {
		t.Fatal("agent-panel missing while open")
	}
	// The dock is the splitter's second pane; its width is the ratio's
	// share of the split, not a fixed 380.
	openPane := mustShape(t, w, open, "agent-split:pane:second")
	if openPane.Width <= geomEps {
		t.Fatalf("open agent pane width=%.1f want > 0", openPane.Width)
	}
	openWidth := openPane.Width

	// Drive the real close path so the ratio tween runs.
	ctrl := &app.Controller{}
	ctrl.AgentToggle(w)
	if st.AgentOpen {
		t.Fatal("AgentToggle did not close the assistant")
	}
	w.TestStep(0)
	_ = w.TestRender(nil)
	w.TestStep(60 * time.Millisecond)
	mid := w.TestRender(nil)
	midPane := mustShape(t, w, mid, "agent-split:pane:second")
	if midPane.Width <= geomEps || midPane.Width >= openWidth-geomEps {
		t.Fatalf("mid-close agent pane width=%.1f want between 0 and %.1f",
			midPane.Width, openWidth)
	}
	if _, ok := findID(mid, "agent-panel"); !ok {
		t.Fatal("agent-panel dropped mid-close; AgentKeepContent should keep content during slide")
	}
}

// TestAgentSplitterIsDraggable guards the regression this fix exists
// for: the assistant divider must be a real Splitter whose drag writes
// the stored ratio, not a fixed-width sliding panel.
func TestAgentSplitterIsDraggable(t *testing.T) {
	i18n.SetLanguage("en")
	st := &app.State{AgentOpen: true, AgentKeepContent: true}
	w := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  1000,
		Height: 700,
		State:  st,
	})
	ctrl := &app.Controller{}
	root := w.TestRender(func(win *gui.Window) gui.View {
		return shell.Root(win, ctrl, shell.Chrome{})
	})
	if _, ok := findID(root, "agent-split"); !ok {
		t.Fatal("agent-split missing; the assistant divider is not a Splitter")
	}
	// Drive the real drag entry point rather than assigning state: this
	// is the path the splitter's OnChange uses.
	ctrl.AgentDockDragged(w, 0.5)
	mid := w.TestRender(nil)
	pane := mustShape(t, w, mid, "agent-split:pane:second")
	split := mustShape(t, w, mid, "agent-split")
	// first-pane ratio 0.5 → the dock takes roughly the right half.
	if pane.Width <= split.Width*0.35 || pane.Width >= split.Width*0.65 {
		t.Fatalf("dock width=%.1f of split %.1f; a dragged ratio must resize it",
			pane.Width, split.Width)
	}
	// The drag is remembered for the next open.
	if st.AgentDockShare <= 0 {
		t.Fatal("drag did not record the dock share")
	}
}
