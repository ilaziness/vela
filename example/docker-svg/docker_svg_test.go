package main

import (
	"path/filepath"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"
)

// TestDockerSVGShot soft-renders the Docker logo at rail and large sizes
// so the broken tessellation can be attached to a go-gui issue without a
// display. PNG lands next to the test binary working directory.
func TestDockerSVGShot(t *testing.T) {
	gui.SetTheme(gui.ThemeDark)
	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  560,
		Height: 520,
		OnInit: func(w *gui.Window) { w.SetView(mainView) },
	})
	out := filepath.Join(t.TempDir(), "docker-svg-shot.png")
	if err := soft.RenderToPNG(win, 2, out); err != nil {
		t.Fatal(err)
	}
	// Also write beside the module for attaching to a go-gui issue.
	local := filepath.Join(".", "docker-svg-shot.png")
	if err := soft.RenderToPNG(win, 2, local); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s and %s", out, local)
}
