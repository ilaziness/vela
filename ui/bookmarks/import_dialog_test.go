package bookmarks

import (
	"errors"
	"testing"

	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/internal/bookmark"
	"github.com/ilaziness/vela/internal/config"
	"github.com/ilaziness/vela/internal/i18n"
)

func TestImportDialogRestoresAfterFileDialogCancel(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)
	st := &State{
		Groups:      []*bookmark.Group{{Name: "work"}},
		ImportGroup: bookmark.ImportedGroupName,
	}
	d := &Deps{Store: &config.Store{}}
	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  760,
		Height: 620,
		State:  st,
		OnInit: func(w *gui.Window) {
			w.SetView(func(*gui.Window) gui.View {
				return gui.Label("base", gui.CurrentTheme().TextStyleBody)
			})
			promptImport(w, d)
		},
	})

	win.TestRender(nil)
	st.ImportGroup = "work"
	win.TestRender(nil)
	ids := win.ResolveID("bm-import-ok")
	if len(ids) == 0 {
		t.Fatal("import dialog confirm button not found")
	}
	if err := win.TestClick(ids[0]); err != nil {
		t.Fatal(err)
	}
	root := win.TestRender(nil)
	if !win.DialogIsVisible() {
		t.Fatal("in-window file browser did not open")
	}
	_ = mustFindLayout(t, win, root, "fb_list")

	win.DialogDismiss()
	root = win.TestRender(nil)
	if st.Busy || st.ImportBusy {
		t.Fatalf("import remained busy after cancel: Busy=%v ImportBusy=%v", st.Busy, st.ImportBusy)
	}
	if st.ImportGroup != "work" {
		t.Fatalf("ImportGroup = %q, want work", st.ImportGroup)
	}
	if len(win.ResolveID("fb_list")) != 0 {
		t.Fatal("file browser should be closed after cancel")
	}
	_ = mustFindLayout(t, win, root, "bm-import-ok")
}

func TestImportDialogShowsFailureFromResult(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)
	st := &State{ImportGroup: bookmark.ImportedGroupName, Busy: true, ImportBusy: true}
	d := &Deps{Store: &config.Store{}}
	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  760,
		Height: 620,
		State:  st,
		OnInit: func(w *gui.Window) {
			w.SetView(func(*gui.Window) gui.View {
				return gui.Label("base", gui.CurrentTheme().TextStyleBody)
			})
			showImportDialog(w, d)
		},
	})

	win.TestRender(nil)
	finishImport(win, d, st.ImportGen, bookmark.ImportResult{}, errors.New("boom"))
	root := win.TestRender(nil)
	if st.Busy || st.ImportBusy {
		t.Fatalf("import remained busy after failure: Busy=%v ImportBusy=%v", st.Busy, st.ImportBusy)
	}
	if st.ImportError == "" {
		t.Fatal("ImportError should be set after failure")
	}
	if findText(root, st.ImportError) == nil {
		t.Fatal("import error text is not shown in the restored dialog")
	}
}

func TestImportDialogNotRestoredOverNewDialog(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)
	st := &State{ImportGroup: bookmark.ImportedGroupName}
	d := &Deps{Store: &config.Store{}}
	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  760,
		Height: 620,
		State:  st,
		OnInit: func(w *gui.Window) {
			w.SetView(func(*gui.Window) gui.View {
				return gui.Label("base", gui.CurrentTheme().TextStyleBody)
			})
			showImportDialog(w, d)
		},
	})

	win.TestRender(nil)
	ids := win.ResolveID("bm-import-ok")
	if len(ids) == 0 {
		t.Fatal("import dialog confirm button not found")
	}
	if err := win.TestClick(ids[0]); err != nil {
		t.Fatal(err)
	}
	win.TestRender(nil)

	win.Dialog(gui.DialogCfg{DialogType: gui.DialogConfirm, Title: "other", Body: "other"})
	win.TestRender(nil)
	if !win.DialogIsVisible() {
		t.Fatal("new dialog should stay visible")
	}
	if len(win.ResolveID("bm-import-ok")) != 0 {
		t.Fatal("import dialog should not replace a newer dialog")
	}
	if st.Busy || st.ImportBusy {
		t.Fatalf("import should stop waiting after browser was replaced: Busy=%v ImportBusy=%v", st.Busy, st.ImportBusy)
	}
}
