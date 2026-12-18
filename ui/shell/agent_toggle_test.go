package shell_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/ui/app"
	"github.com/ilaziness/vela/ui/shell"
)

const geomEps float32 = 1

// TestAgentToggleKeepsStageIDs guards the always-mounted agent Sidebar:
// focus, blur tracking and scroll offsets are keyed by effective ID, so
// building the dock only while open would re-key the stage on toggle.
func TestAgentToggleKeepsStageIDs(t *testing.T) {
	st := &app.State{}
	w := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  1000,
		Height: 700,
		State:  st,
	})
	closed := collectEffectiveIDs(t, w)
	if !hasLeafID(closed, "session-tabs") {
		t.Fatal("session-tabs missing while the assistant is closed")
	}
	if !hasIDPrefix(closed, "agent-split") {
		t.Fatal("agent splitter is not mounted while closed")
	}

	st.AgentOpen = true
	open := collectEffectiveIDs(t, w)
	st.AgentOpen = false
	closedAgain := collectEffectiveIDs(t, w)

	assertIDsKept(t, closed, open, "opening the assistant")
	assertIDsKept(t, closed, closedAgain, "closing it again")
}

func TestAgentToggleKeepsStageIDsFrameless(t *testing.T) {
	st := &app.State{Frameless: true}
	w := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  1000,
		Height: 700,
		State:  st,
	})
	closed := collectEffectiveIDs(t, w)
	if !hasLeafID(closed, "session-tabs") {
		t.Fatal("frameless tab bar missing while the assistant is closed")
	}
	// Tab bar stays outside the agent row (full-width caption).
	for id := range closed {
		if strings.Contains(id, "agent-split") && strings.HasSuffix(id, "session-tabs") {
			t.Fatalf("frameless tab bar is under the agent Sidebar: %q", id)
		}
	}
	if !hasIDPrefix(closed, "connect-proto-") {
		t.Fatal("connect form missing while assistant closed")
	}

	st.AgentOpen = true
	open := collectEffectiveIDs(t, w)
	st.AgentOpen = false
	closedAgain := collectEffectiveIDs(t, w)

	assertIDsKept(t, closed, open, "opening the assistant")
	assertIDsKept(t, closed, closedAgain, "closing it again")
}

func TestAgentPanelGeometryFramed(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)
	st := &app.State{AgentOpen: true}
	w, root := renderShell(t, st, "agent-geom-framed.png")
	tabs := mustShape(t, w, root, "session-tabs")
	hdr := mustShape(t, w, root, "agent-header")
	if absDiff(hdr.Y, tabs.Y) > geomEps {
		t.Fatalf("framed agent-header Y=%.1f tab Y=%.1f, want same row", hdr.Y, tabs.Y)
	}
	sb := mustShape(t, w, root, "agent-split")
	if hdr.X+geomEps < sb.X {
		t.Fatalf("framed agent-header X=%.1f not inside agent-split x=%.1f", hdr.X, sb.X)
	}
	// The dock sits in the splitter's second pane, so the assistant
	// never covers the terminal.
	if hdr.X+geomEps < sb.X+sb.Width/2 {
		t.Fatalf("framed agent-header X=%.1f not in the splitter's right pane (split x=%.1f w=%.1f)",
			hdr.X, sb.X, sb.Width)
	}
}

func TestAgentPanelGeometryFrameless(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)
	st := &app.State{Frameless: true, AgentOpen: true}
	w, root := renderShell(t, st, "agent-geom-frameless.png")
	tabs := mustShape(t, w, root, "session-tabs")
	sb := mustShape(t, w, root, "agent-split")
	hdr := mustShape(t, w, root, "agent-header")

	if hdr.Y+geomEps < tabs.Y+tabs.Height {
		t.Fatalf("frameless agent-header Y=%.1f sits in the tab row (tab y=%.1f h=%.1f)",
			hdr.Y, tabs.Y, tabs.Height)
	}
	tabRight := tabs.X + tabs.Width
	sbRight := sb.X + sb.Width
	if absDiff(tabRight, sbRight) > geomEps {
		t.Fatalf("frameless tab right=%.1f agent-split right=%.1f, want full-width align", tabRight, sbRight)
	}
	hdrRight := hdr.X + hdr.Width
	if absDiff(hdrRight, sbRight) > geomEps {
		t.Fatalf("frameless agent-header right=%.1f agent-split right=%.1f, want docked to the right pane",
			hdrRight, sbRight)
	}
	if hdr.X <= tabs.X+tabs.Width/2 {
		t.Fatalf("frameless agent-header X=%.1f not in the right half (tab w=%.1f)",
			hdr.X, tabs.Width)
	}
}

// TestAgentSlideStartsFromCollapsedEdge guards the pop-then-slide
// regression: the frame right after the toggle must render the dock at
// the collapsed edge, not at the resting width. Before this fix the
// first frame used the default ratio and the dock jumped to ~280px
// before animating.
func TestAgentSlideStartsFromCollapsedEdge(t *testing.T) {
	i18n.SetLanguage("en")
	st := &app.State{AgentOpen: false, AgentKeepContent: true}
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 1000, Height: 700, State: st})
	_ = w.TestRender(func(win *gui.Window) gui.View {
		return shell.Root(win, &app.Controller{}, shell.Chrome{})
	})

	ctrl := &app.Controller{}
	ctrl.AgentToggle(w)
	first := w.TestRender(nil)
	pane := mustShape(t, w, first, "agent-split:pane:second")
	if pane.Width > 2 {
		t.Fatalf("first open frame dock width=%.1f want ~0 (must not jump to rest width)", pane.Width)
	}

	// It then grows monotonically to the resting width.
	prev := pane.Width
	for i := 0; i < 10; i++ {
		w.TestStep(40 * time.Millisecond)
		cur := mustShape(t, w, w.TestRender(nil), "agent-split:pane:second")
		if cur.Width+1 < prev {
			t.Fatalf("open slide went backwards: %.1f -> %.1f", prev, cur.Width)
		}
		prev = cur.Width
	}
	if prev < 200 {
		t.Fatalf("open slide settled at %.1f, want the resting dock width", prev)
	}
}

// TestAgentCollapseReachesZero checks the close slide is not pinned by
// the pane minimum: it must pass well below MinSize instead of stopping
// there and jumping.
func TestAgentCollapseReachesZero(t *testing.T) {
	i18n.SetLanguage("en")
	st := &app.State{AgentOpen: true, AgentKeepContent: true}
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 1000, Height: 700, State: st})
	_ = w.TestRender(func(win *gui.Window) gui.View {
		return shell.Root(win, &app.Controller{}, shell.Chrome{})
	})

	ctrl := &app.Controller{}
	ctrl.AgentToggle(w)
	var smallest float32 = 1 << 30
	for i := 0; i < 12; i++ {
		w.TestStep(40 * time.Millisecond)
		cur := mustShape(t, w, w.TestRender(nil), "agent-split:pane:second")
		if cur.Width < smallest {
			smallest = cur.Width
		}
	}
	if smallest > 2 {
		t.Fatalf("close slide bottomed at %.1f; the pane minimum is pinning the collapse", smallest)
	}
}

// TestAgentDefaultDockWidth pins the default width: the dock opens at
// AgentDefaultWidth, clearly narrower than the old fixed 380px, and the
// minimum stays below the default so the default is draggable both ways.
func TestAgentDefaultDockWidth(t *testing.T) {
	i18n.SetLanguage("en")
	st := &app.State{AgentOpen: true, AgentKeepContent: true}
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 1000, Height: 700, State: st})
	// First frame reports the stage width; the second resolves the pixel
	// default into its share of the split.
	_ = w.TestRender(func(win *gui.Window) gui.View {
		return shell.Root(win, &app.Controller{}, shell.Chrome{})
	})
	root := w.TestRender(nil)
	pane := mustShape(t, w, root, "agent-split:pane:second")
	if absDiff(pane.Width, app.AgentDefaultWidth) > 4 {
		t.Fatalf("default dock width=%.1f want %.0f", pane.Width, app.AgentDefaultWidth)
	}
	if pane.Width <= app.AgentMinWidth+4 {
		t.Fatalf("default dock width=%.1f sits on the minimum; it must be draggable both ways", pane.Width)
	}
}

// TestAgentDefaultDockIsWidthNotShare guards the default against growing
// on wide windows. The default is a pixel width, so a 1366 or 1440
// laptop must not open a wider dock than a 1000px window; a ratio-based
// default did exactly that.
func TestAgentDefaultDockIsWidthNotShare(t *testing.T) {
	i18n.SetLanguage("en")
	var widths []float32
	for _, win := range []int{1000, 1366, 1440, 1920} {
		st := &app.State{AgentOpen: true, AgentKeepContent: true}
		w := gui.NewTestWindow(t, gui.WindowCfg{Width: win, Height: 700, State: st})
		_ = w.TestRender(func(win *gui.Window) gui.View {
			return shell.Root(win, &app.Controller{}, shell.Chrome{})
		})
		// Second frame: the stage width is reported from the first.
		pane := mustShape(t, w, w.TestRender(nil), "agent-split:pane:second")
		widths = append(widths, pane.Width)
	}
	base := widths[0]
	for i, got := range widths[1:] {
		if absDiff(got, base) > 4 {
			t.Fatalf("dock width at window %d = %.1f, want ~%.1f (a pixel default must not scale with the window)",
				[]int{1366, 1440, 1920}[i], got, base)
		}
	}
}

// TestAgentDockRestoresSavedWidth checks a width saved by a previous run
// reopens the dock at that width instead of the default.
func TestAgentDockRestoresSavedWidth(t *testing.T) {
	i18n.SetLanguage("en")
	st := &app.State{AgentOpen: true, AgentKeepContent: true, AgentDockWidth: 440}
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 1000, Height: 700, State: st})
	// First frame reports the stage width; the second resolves the saved
	// pixel width into its share of the split.
	_ = w.TestRender(func(win *gui.Window) gui.View {
		return shell.Root(win, &app.Controller{}, shell.Chrome{})
	})
	pane := mustShape(t, w, w.TestRender(nil), "agent-split:pane:second")
	if absDiff(pane.Width, 440) > 4 {
		t.Fatalf("restored dock width=%.1f want 440", pane.Width)
	}
}

// TestAgentReopenAfterNarrowDragDoesNotSnap guards the snap Spec review
// found: a drag to the narrowest allowed share animated to ~48px and
// then jumped to the 240px pane minimum on the frame the slide ended.
func TestAgentReopenAfterNarrowDragDoesNotSnap(t *testing.T) {
	i18n.SetLanguage("en")
	st := &app.State{AgentOpen: true, AgentKeepContent: true}
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 1000, Height: 700, State: st})
	_ = w.TestRender(func(win *gui.Window) gui.View {
		return shell.Root(win, &app.Controller{}, shell.Chrome{})
	})
	_ = w.TestRender(nil)
	ctrl := &app.Controller{}

	// Drag to the narrowest share the clamp allows.
	ctrl.AgentDockDragged(w, 0.95)
	ctrl.AgentToggle(w) // close
	for i := 0; i < 10; i++ {
		w.TestStep(40 * time.Millisecond)
		_ = w.TestRender(nil)
	}
	ctrl.AgentToggle(w) // reopen

	var prev float32
	for i := 0; i < 12; i++ {
		cur := mustShape(t, w, w.TestRender(nil), "agent-split:pane:second")
		// A snap shows up as a single ~190px step at the pane minimum;
		// the ease-out curve's own steepest frame is ~90px.
		if i > 3 && cur.Width-prev > 120 {
			t.Fatalf("reopen frame %d jumped %.1f -> %.1f (snap at the pane minimum)",
				i, prev, cur.Width)
		}
		prev = cur.Width
		w.TestStep(40 * time.Millisecond)
	}
}

func collectEffectiveIDs(t *testing.T, w *gui.Window) map[string]struct{} {
	t.Helper()
	w.TestRender(func(win *gui.Window) gui.View {
		return shell.Root(win, &app.Controller{}, shell.Chrome{})
	})
	ids := make(map[string]struct{})
	for _, id := range w.EffectiveIDs() {
		ids[id] = struct{}{}
	}
	return ids
}

func renderShell(t *testing.T, st *app.State, pngName string) (*gui.Window, *gui.Layout) {
	t.Helper()
	w := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  1000,
		Height: 700,
		State:  st,
	})
	root := w.TestRender(func(win *gui.Window) gui.View {
		return shell.Root(win, &app.Controller{}, shell.Chrome{})
	})
	png := filepath.Join(t.TempDir(), pngName)
	if err := soft.RenderToPNG(w, 2, png); err != nil {
		t.Fatal(err)
	}
	return w, root
}

func mustShape(t *testing.T, w *gui.Window, root *gui.Layout, leaf string) *gui.Shape {
	t.Helper()
	ids := w.ResolveID(leaf)
	if len(ids) == 0 {
		t.Fatalf("ResolveID(%q) empty", leaf)
	}
	for _, id := range ids {
		if ly, ok := root.FindByID(id); ok && ly.Shape != nil {
			return ly.Shape
		}
	}
	t.Fatalf("no layout for leaf %q (resolved %v)", leaf, ids)
	return nil
}

func assertIDsKept(t *testing.T, before, after map[string]struct{}, step string) {
	t.Helper()
	for id := range before {
		if _, ok := after[id]; !ok {
			t.Errorf("%s dropped stage ID %q", step, id)
		}
	}
}

// hasLeafID reports whether a leaf is present under any ID scope. The
// agent dock nests the stage under the splitter, so stage IDs carry an
// "agent-split:pane:first:" prefix.
func hasLeafID(ids map[string]struct{}, leaf string) bool {
	for id := range ids {
		if id == leaf || strings.HasSuffix(id, ":"+leaf) {
			return true
		}
	}
	return false
}

// hasIDPrefix matches a leaf prefix under any ID scope, for the same
// reason hasLeafID does.
func hasIDPrefix(ids map[string]struct{}, prefix string) bool {
	for id := range ids {
		if strings.HasPrefix(id, prefix) || strings.Contains(id, ":"+prefix) {
			return true
		}
	}
	return false
}

func absDiff(a, b float32) float32 {
	if a > b {
		return a - b
	}
	return b - a
}
