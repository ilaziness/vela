package shell_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/ui/app"
	"github.com/ilaziness/vela/ui/protocol"
	"github.com/ilaziness/vela/ui/shell"
)

// twoTabState is two idle session tabs with the first one active.
func twoTabState() *app.State {
	return &app.State{
		ActiveTab: "t1",
		Tabs: []app.Tab{
			{ID: "t1", Kind: app.TabSession, Title: "one"},
			{ID: "t2", Kind: app.TabSession, Title: "two"},
		},
	}
}

// TestTabSwitchFadesContent guards the main-window tab fade: switching
// the active tab starts the incoming pane transparent and settles at
// full opacity, without moving the pane or fading the tab bar.
func TestTabSwitchFadesContent(t *testing.T) {
	i18n.SetLanguage("en")
	st := twoTabState()
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 1100, Height: 700, State: st})
	render := func(win *gui.Window) gui.View {
		return shell.Root(win, &app.Controller{}, shell.Chrome{})
	}

	_ = w.TestRender(render)
	// The first paint fades in too; let it settle before measuring the
	// switch so the starting opacity is the resting one.
	w.TestStep(400 * time.Millisecond)
	root := w.TestRender(nil)
	rest := mustShape(t, w, root, "pane-cell-t1-0")
	if rest.Opacity < 0.999 {
		t.Fatalf("resting pane opacity=%.2f, want 1", rest.Opacity)
	}
	start := *rest

	w.TestStep(0)
	st.ActiveTab = "t2"
	root = w.TestRender(nil)
	pane := mustShape(t, w, root, "pane-cell-t2-0")
	if pane.Opacity > 0.01 {
		t.Fatalf("switched-in pane opacity=%.2f, want ~0", pane.Opacity)
	}
	if op := mustShape(t, w, root, "session-tabs").Opacity; op < 0.999 {
		t.Fatalf("tab bar opacity=%.2f, want 1 (only the content fades)", op)
	}

	w.TestStep(140 * time.Millisecond)
	root = w.TestRender(nil)
	pane = mustShape(t, w, root, "pane-cell-t2-0")
	t.Logf("mid-fade pane opacity=%.2f", pane.Opacity)
	if pane.Opacity <= 0 || pane.Opacity >= 1 {
		t.Fatalf("mid-fade pane opacity=%.2f, want between 0 and 1", pane.Opacity)
	}
	// The fade is opacity only: the wrapper must not move the pane.
	if absDiff(pane.X, start.X) > geomEps || absDiff(pane.Y, start.Y) > geomEps ||
		absDiff(pane.Width, start.Width) > geomEps || absDiff(pane.Height, start.Height) > geomEps {
		t.Fatalf("fade moved the pane: start=%.1f,%.1f %.1fx%.1f mid=%.1f,%.1f %.1fx%.1f",
			start.X, start.Y, start.Width, start.Height,
			pane.X, pane.Y, pane.Width, pane.Height)
	}

	w.TestStep(400 * time.Millisecond)
	root = w.TestRender(nil)
	settled := mustShape(t, w, root, "pane-cell-t2-0")
	if settled.Opacity < 0.999 {
		t.Fatalf("settled pane opacity=%.2f, want 1", settled.Opacity)
	}
	if absDiff(settled.X, start.X) > geomEps || absDiff(settled.Y, start.Y) > geomEps ||
		absDiff(settled.Width, start.Width) > geomEps || absDiff(settled.Height, start.Height) > geomEps {
		t.Fatalf("settled pane moved: start=%.1f,%.1f %.1fx%.1f settled=%.1f,%.1f %.1fx%.1f",
			start.X, start.Y, start.Width, start.Height,
			settled.X, settled.Y, settled.Width, settled.Height)
	}

	// Preview for local inspection only (AGENTS §6); the opacity and
	// geometry assertions above are the regression guard.
	png := filepath.Join(t.TempDir(), "shell-tab-fade.png")
	if err := soft.RenderToPNG(w, 2, png); err != nil {
		t.Fatal(err)
	}
}

// TestConnectToTerminalFadesContent guards the in-tab content change:
// connecting flips the same tab from its form to the terminal, which
// must fade in like any other newly shown region instead of popping in.
func TestConnectToTerminalFadesContent(t *testing.T) {
	i18n.SetLanguage("en")
	st := &app.State{
		ActiveTab: "t1",
		Tabs:      []app.Tab{{ID: "t1", Kind: app.TabConnect}},
	}
	ctrl := app.NewController(nil, protocol.NewRegistry(), nil)
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 1100, Height: 700, State: st})
	render := func(win *gui.Window) gui.View {
		return shell.Root(win, ctrl, shell.Chrome{})
	}

	_ = w.TestRender(render)
	w.TestStep(400 * time.Millisecond)
	root := w.TestRender(nil)
	if op := mustShape(t, w, root, "connect-proto-t1").Opacity; op < 0.999 {
		t.Fatalf("resting form opacity=%.2f, want 1", op)
	}

	w.TestStep(0)
	st.Tabs[0].Kind = app.TabSession
	root = w.TestRender(nil)
	if op := mustShape(t, w, root, "pane-cell-t1-0").Opacity; op > 0.01 {
		t.Fatalf("terminal after connect opacity=%.2f, want ~0 (it must fade in)", op)
	}

	w.TestStep(400 * time.Millisecond)
	root = w.TestRender(nil)
	if op := mustShape(t, w, root, "pane-cell-t1-0").Opacity; op < 0.999 {
		t.Fatalf("settled terminal opacity=%.2f, want 1", op)
	}
}
