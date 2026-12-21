package main

import (
	"path/filepath"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"
)

// TestMarkdownScrollLayout checks the three-block layout and the
// vertical overflow of the middle scroll region.
func TestMarkdownScrollLayout(t *testing.T) {
	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  windowWidth,
		Height: windowHeight,
		OnInit: func(w *gui.Window) { w.SetView(mainView) },
	})

	png := filepath.Join(t.TempDir(), "shot.png")
	if err := soft.RenderToPNG(win, 2, png); err != nil {
		t.Fatal(err)
	}

	root := win.TestRender(nil)
	bounds := map[string][4]float32{}
	for _, leaf := range []string{"top-title", "markdown-scroll", "bottom-example", "markdown-doc"} {
		for _, id := range win.ResolveID(leaf) {
			if ly, ok := root.FindByID(id); ok {
				bounds[leaf] = [4]float32{ly.Shape.X, ly.Shape.Y, ly.Shape.Width, ly.Shape.Height}
			}
		}
	}

	if got := bounds["top-title"][3]; got != topHeight {
		t.Errorf("top-title height = %.1f, want %d", got, topHeight)
	}
	if got := bounds["bottom-example"][3]; got != bottomHeight {
		t.Errorf("bottom-example height = %.1f, want %d", got, bottomHeight)
	}
	top, scroll, bottom := bounds["top-title"], bounds["markdown-scroll"], bounds["bottom-example"]
	if scroll[1] < top[1]+top[3] || scroll[1]+scroll[3] > bottom[1] {
		t.Errorf("markdown-scroll must sit between the fixed blocks: top=%v scroll=%v bottom=%v", top, scroll, bottom)
	}
	if doc := bounds["markdown-doc"]; doc[3] <= scroll[3] {
		t.Errorf("markdown-doc height %.1f should exceed viewport %.1f", doc[3], scroll[3])
	}

	overflow, ok := win.ScrollOverflowY("markdown-scroll")
	if !ok || overflow <= 0 {
		t.Errorf("markdown-scroll overflow Y = %.1f (scrollable=%v), want > 0", overflow, ok)
	}
}
