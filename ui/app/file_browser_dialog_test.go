package app

import (
	"path/filepath"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"

	"github.com/ilaziness/vela/internal/i18n"
)

func TestInWindowFileDialogOpens(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)

	const sessID = "s1"
	cases := []struct {
		name string
		png  string
		open func(*Controller, *gui.Window)
	}{
		{
			name: "folder",
			png:  "file-browser-folder.png",
			open: func(c *Controller, w *gui.Window) {
				c.SFTPDownloadRemotePathsDialog(w, sessID, []string{"/remote/a.txt"})
			},
		},
		{
			name: "open",
			png:  "file-browser-open.png",
			open: func(c *Controller, w *gui.Window) {
				c.SFTPUploadFileDialog(w, sessID)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := &State{SFTP: map[string]*SFTPState{
				sessID: {LocalDir: t.TempDir()},
			}}
			c := &Controller{}
			win := gui.NewTestWindow(t, gui.WindowCfg{
				Width:  900,
				Height: 700,
				State:  st,
				OnInit: func(w *gui.Window) {
					w.SetView(func(*gui.Window) gui.View {
						return gui.Label("base", gui.CurrentTheme().TextStyleBody)
					})
					tc.open(c, w)
				},
			})

			png := filepath.Join(t.TempDir(), tc.png)
			win.TestStep(0)
			if err := soft.RenderToPNG(win, 2, png); err != nil {
				t.Fatal(err)
			}
			if !win.DialogIsVisible() {
				t.Fatal("in-window file browser did not open")
			}

			root := win.TestRender(nil)
			list := mustDialogLayout(t, win, root, "fb_list")
			ok := mustDialogLayout(t, win, root, "fb_ok")
			t.Logf("list x=%.1f y=%.1f w=%.1f h=%.1f; ok w=%.1f h=%.1f",
				list.Shape.X, list.Shape.Y, list.Shape.Width, list.Shape.Height,
				ok.Shape.Width, ok.Shape.Height)
			if list.Shape.Width <= 0 || list.Shape.Height <= 0 {
				t.Fatalf("file list has no size: w=%.1f h=%.1f", list.Shape.Width, list.Shape.Height)
			}
			if ok.Shape.Width <= 0 || ok.Shape.Height <= 0 {
				t.Fatalf("file browser OK button has no size: w=%.1f h=%.1f", ok.Shape.Width, ok.Shape.Height)
			}
		})
	}
}

func mustDialogLayout(t *testing.T, win *gui.Window, root *gui.Layout, leaf string) *gui.Layout {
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
