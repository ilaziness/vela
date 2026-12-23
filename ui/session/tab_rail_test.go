package session

import (
	"path/filepath"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"
	"github.com/go-gui-org/go-gui/gui/svg"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/internal/termio"
	"github.com/ilaziness/vela/ui/app"
)

func TestTabRailToolIconGeometry(t *testing.T) {
	i18n.SetLanguage("en")
	tab := &app.Tab{
		ID: "t1", Kind: app.TabSession, SessID: "s1",
		Status: app.TabStatusConnected, Protocol: termio.ProtocolSSH,
		CommandsOpen: true,
	}
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 64, Height: 320})
	w.SetSvgParser(svg.New())
	root := w.TestRender(func(*gui.Window) gui.View {
		return gui.Row(gui.ContainerCfg{
			Sizing: gui.FillFill,
			Content: []gui.View{
				TabRail(&app.Controller{}, tab),
			},
		})
	})

	png := filepath.Join(t.TempDir(), "tab-rail.png")
	if err := soft.RenderToPNG(w, 2, png); err != nil {
		t.Fatal(err)
	}

	th := gui.CurrentTheme()
	iconSize := th.TextStyleIconLarge.Size
	rail, ok := findLayoutID(root, "tool-rail")
	if !ok || rail.Shape == nil {
		t.Fatal("missing tool-rail")
	}
	if rail.Shape.Width != toolRailWidth {
		t.Fatalf("rail width = %v, want %v", rail.Shape.Width, toolRailWidth)
	}
	t.Logf("rail width=%.1f button=%.1fx%.1f icon=%.1fx%.1f",
		rail.Shape.Width, toolBtnSize, toolBtnSize, iconSize, iconSize)
	for _, id := range []string{"tool-commands", "tool-sftp", "tool-perf", "tool-tunnel", "tool-transfer", "tool-docker"} {
		btn, ok := findLayoutID(root, id)
		if !ok || btn.Shape == nil {
			t.Fatalf("missing %s", id)
		}
		if btn.Shape.Width != toolBtnSize || btn.Shape.Height != toolBtnSize {
			t.Fatalf("%s size = %.1fx%.1f, want %.1fx%.1f",
				id, btn.Shape.Width, btn.Shape.Height, toolBtnSize, toolBtnSize)
		}
		if !hasLeafSize(btn, iconSize) {
			t.Fatalf("%s missing %.1fx%.1f icon leaf", id, iconSize, iconSize)
		}
	}
}

func hasLeafSize(ly *gui.Layout, size float32) bool {
	if ly == nil || ly.Shape == nil {
		return false
	}
	if len(ly.Children) == 0 && ly.Shape.Width == size && ly.Shape.Height == size {
		return true
	}
	for i := range ly.Children {
		if hasLeafSize(&ly.Children[i], size) {
			return true
		}
	}
	return false
}
