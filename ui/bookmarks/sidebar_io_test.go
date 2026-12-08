package bookmarks

import (
	"testing"

	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/internal/i18n"
)

func TestSidebarBookmarkIORowBelowSSH(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)
	w := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  320,
		Height: 520,
		State:  &State{},
	})
	root := w.TestRender(func(win *gui.Window) gui.View {
		return sidebar(win, nil)
	})

	sshImport := mustFindLayout(t, w, root, "bm-import")
	sshExport := mustFindLayout(t, w, root, "bm-export")
	bmImport := mustFindLayout(t, w, root, "bm-import-bookmarks")
	bmExport := mustFindLayout(t, w, root, "bm-export-bookmarks")

	t.Logf("ssh import y=%.1f export y=%.1f; bookmarks import y=%.1f export y=%.1f",
		sshImport.Shape.Y, sshExport.Shape.Y, bmImport.Shape.Y, bmExport.Shape.Y)

	if sshImport.Shape.Y != sshExport.Shape.Y {
		t.Fatalf("SSH import/export should share a row: y %.1f vs %.1f", sshImport.Shape.Y, sshExport.Shape.Y)
	}
	if bmImport.Shape.Y != bmExport.Shape.Y {
		t.Fatalf("bookmark import/export should share a row: y %.1f vs %.1f", bmImport.Shape.Y, bmExport.Shape.Y)
	}
	if !(bmImport.Shape.Y > sshImport.Shape.Y) {
		t.Fatalf("bookmark IO row should be below SSH IO row: bookmarks y=%.1f ssh y=%.1f",
			bmImport.Shape.Y, sshImport.Shape.Y)
	}
}

func mustFindLayout(t *testing.T, win *gui.Window, root *gui.Layout, leaf string) *gui.Layout {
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
