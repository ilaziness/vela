package toolsui

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/internal/tools"
)

// fadeShape resolves a leaf and returns its laid-out shape.
func fadeShape(t *testing.T, win *gui.Window, root *gui.Layout, leaf string) *gui.Shape {
	t.Helper()
	ids := win.ResolveID(leaf)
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

// TestLeftMenuSwitchFadesPanel guards the toolbox fade: a left-menu
// click starts the incoming tool panel transparent and settles at full
// opacity, while the menu itself stays opaque.
func TestLeftMenuSwitchFadesPanel(t *testing.T) {
	i18n.SetLanguage("en")
	st := &State{}
	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  960,
		Height: 680,
		State:  st,
		OnInit: func(w *gui.Window) {
			w.SetView(func(win *gui.Window) gui.View {
				return Root(win, &Deps{Core: tools.New()})
			})
		},
	})

	_ = win.TestRender(nil)
	// The first paint fades in too; settle it before measuring a switch.
	win.TestStep(400 * time.Millisecond)
	root := win.TestRender(nil)
	if op := fadeShape(t, win, root, "tools-json-input").Opacity; op < 0.999 {
		t.Fatalf("resting panel opacity=%.2f, want 1", op)
	}

	win.TestStep(0)
	nav := win.ResolveID("tools-nav-timestamp")
	if len(nav) == 0 {
		t.Fatal("missing tools-nav-timestamp")
	}
	if err := win.TestClick(nav[0]); err != nil {
		t.Fatal(err)
	}
	// The menu is a pure mouse target: a focused row would keep a blue ring.
	if win.FocusID() == nav[0] {
		t.Fatal("nav item took focus; the clicked row keeps a focus ring")
	}
	if st.ActiveID != "timestamp" {
		t.Fatalf("ActiveID = %q, want timestamp", st.ActiveID)
	}
	root = win.TestRender(nil)
	if op := fadeShape(t, win, root, "tools-ts-input").Opacity; op > 0.01 {
		t.Fatalf("switched-in panel opacity=%.2f, want ~0", op)
	}
	if op := fadeShape(t, win, root, "tools-nav").Opacity; op < 0.999 {
		t.Fatalf("left menu opacity=%.2f, want 1 (only the panel fades)", op)
	}

	win.TestStep(140 * time.Millisecond)
	root = win.TestRender(nil)
	if op := fadeShape(t, win, root, "tools-ts-input").Opacity; op <= 0 || op >= 1 {
		t.Fatalf("mid-fade panel opacity=%.2f, want between 0 and 1", op)
	}

	win.TestStep(400 * time.Millisecond)
	root = win.TestRender(nil)
	if op := fadeShape(t, win, root, "tools-ts-input").Opacity; op < 0.999 {
		t.Fatalf("settled panel opacity=%.2f, want 1", op)
	}

	// Preview for local inspection only (AGENTS §6).
	png := filepath.Join(t.TempDir(), "tools-content-fade.png")
	if err := soft.RenderToPNG(win, 2, png); err != nil {
		t.Fatal(err)
	}
}
