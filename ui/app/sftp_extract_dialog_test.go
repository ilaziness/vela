package app

import (
	"path/filepath"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"

	"github.com/ilaziness/vela/internal/i18n"
)

func TestExtractDialogLayout(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)

	const sessID = "s1"
	st := &State{
		SFTP: map[string]*SFTPState{
			sessID: {RemoteDir: "/home/user"},
		},
	}
	c := &Controller{}
	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  440,
		Height: 220,
		State:  st,
		OnInit: func(w *gui.Window) {
			w.SetView(func(w *gui.Window) gui.View {
				return c.extractDialogBody(w, sessID, nil, []string{"/home/user/a.tar.gz"})
			})
		},
	})
	png := filepath.Join(t.TempDir(), "extract-dialog.png")
	if err := soft.RenderToPNG(win, 2, png); err != nil {
		t.Fatal(err)
	}
	root := win.TestRender(nil)
	hint := mustExtractLayout(t, win, root, "sftp-extract-hint")
	input := mustExtractLayout(t, win, root, "sftp-extract-dest")
	okBtn := mustExtractLayout(t, win, root, "sftp-extract-ok")
	cancel := mustExtractLayout(t, win, root, "sftp-extract-cancel")

	t.Logf("hint y=%.1f h=%.1f input x=%.1f y=%.1f w=%.1f h=%.1f ok x=%.1f y=%.1f cancel x=%.1f y=%.1f",
		hint.Shape.Y, hint.Shape.Height,
		input.Shape.X, input.Shape.Y, input.Shape.Width, input.Shape.Height,
		okBtn.Shape.X, okBtn.Shape.Y, cancel.Shape.X, cancel.Shape.Y)

	if !(hint.Shape.Y < input.Shape.Y && input.Shape.Y < okBtn.Shape.Y) {
		t.Fatalf("want hint above input above buttons, hint=%.1f input=%.1f ok=%.1f",
			hint.Shape.Y, input.Shape.Y, okBtn.Shape.Y)
	}
	if input.Shape.Width < 300 {
		t.Fatalf("dest input width=%.1f, want a full path field (>=300)", input.Shape.Width)
	}
	if input.Shape.Height < 24 {
		t.Fatalf("dest input height=%.1f, want a text field (>=24)", input.Shape.Height)
	}
	if okBtn.Shape.X >= cancel.Shape.X {
		t.Fatalf("want OK left of Cancel, ok=%.1f cancel=%.1f", okBtn.Shape.X, cancel.Shape.X)
	}
	if abs32(okBtn.Shape.Y-cancel.Shape.Y) > 1 {
		t.Fatalf("buttons not on one row, ok y=%.1f cancel y=%.1f", okBtn.Shape.Y, cancel.Shape.Y)
	}
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func mustExtractLayout(t *testing.T, win *gui.Window, root *gui.Layout, leaf string) *gui.Layout {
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
