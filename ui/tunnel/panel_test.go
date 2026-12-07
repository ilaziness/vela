package tunnelui

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/ui/app"
)

func TestTunnelPanelHorizontalPadding(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)

	tab := &app.Tab{ID: "tab1", SessID: "sess1"}
	ctrl := &app.Controller{}

	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  400,
		Height: 240,
		State:  &app.State{},
		OnInit: func(w *gui.Window) {
			ctrl.SetWindow(w)
			w.SetView(func(w *gui.Window) gui.View {
				return TunnelPanel(ctrl, tab)
			})
		},
	})
	png := filepath.Join(t.TempDir(), "tunnel-pad.png")
	if err := soft.RenderToPNG(win, 2, png); err != nil {
		t.Fatal(err)
	}

	root := win.TestRender(nil)
	panel := mustFind(t, win, root, "tunnel-panel-tab1")
	title := mustFind(t, win, root, "tunnel-title-tab1")
	create := mustFind(t, win, root, "tunnel-create-tab1")

	left := title.Shape.X - panel.Shape.X
	right := (panel.Shape.X + panel.Shape.Width) - (create.Shape.X + create.Shape.Width)
	t.Logf("title left=%.1f create right=%.1f create.w=%.1f", left, right, create.Shape.Width)
	if math.Abs(float64(left-right)) > 2 {
		t.Fatalf("header content L/R padding mismatch: left=%.1f right=%.1f", left, right)
	}
	if left < 6 {
		t.Fatalf("header left padding too small: %.1f", left)
	}
	if create.Shape.Width > 36 {
		t.Fatalf("create button too wide (padding not compacted): w=%.1f", create.Shape.Width)
	}
}

func mustFind(t *testing.T, win *gui.Window, root *gui.Layout, leaf string) *gui.Layout {
	t.Helper()
	ids := win.ResolveID(leaf)
	if len(ids) == 0 {
		t.Fatalf("ResolveID(%q) empty", leaf)
	}
	for _, id := range ids {
		if ly, ok := root.FindByID(id); ok && ly.Shape != nil {
			return ly
		}
	}
	t.Fatalf("no layout for leaf %q (resolved %v)", leaf, ids)
	return nil
}
