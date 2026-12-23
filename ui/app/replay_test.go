package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/internal/termio"
)

func TestRecordingDirPrefersRecordDir(t *testing.T) {
	dir := t.TempDir()
	c := &Controller{}
	c.termCfg.RecordDir = dir
	got, err := c.recordingDir()
	if err != nil {
		t.Fatal(err)
	}
	if got != dir {
		t.Fatalf("recordingDir = %q, want %q", got, dir)
	}
}

func TestListRecordingsFiltersAndSorts(t *testing.T) {
	dir := t.TempDir()
	older := filepath.Join(dir, "2026-01-01T00-00-00-old.gtr")
	newer := filepath.Join(dir, "2026-01-02T00-00-00-new.GTR")
	for _, p := range []string{older, newer, filepath.Join(dir, "notes.txt")} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "dir.gtr"), 0o755); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	newTime := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(older, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(newer, newTime, newTime); err != nil {
		t.Fatal(err)
	}

	c := &Controller{}
	items, err := c.listRecordings(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("items = %d, want 2: %+v", len(items), items)
	}
	if items[0].path != newer || items[1].path != older {
		t.Fatalf("order = %q, %q; want newest first", items[0].path, items[1].path)
	}
}

func TestListRecordingsMissingDir(t *testing.T) {
	c := &Controller{}
	items, err := c.listRecordings(filepath.Join(t.TempDir(), "missing"))
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 0 {
		t.Fatalf("items = %+v, want empty", items)
	}
}

func TestRecordingPickerRestoresAfterFileDialogCancel(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)
	path := filepath.Join(t.TempDir(), "demo.gtr")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := &Controller{}
	picker := &recordingPickerState{
		tabID: "tab-1",
		dir:   filepath.Dir(path),
		items: []recordingItem{{name: "demo.gtr", path: path}},
	}
	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  760,
		Height: 620,
		OnInit: func(w *gui.Window) {
			w.SetView(func(*gui.Window) gui.View {
				return gui.Label("base", gui.CurrentTheme().TextStyleBody)
			})
			c.showRecordingPickerDialog(w, picker)
		},
	})

	win.TestRender(nil)
	ids := win.ResolveID("recording-pick-file")
	if len(ids) == 0 {
		t.Fatal("recording picker file button not found")
	}
	if err := win.TestClick(ids[0]); err != nil {
		t.Fatal(err)
	}
	root := win.TestRender(nil)
	if !win.DialogIsVisible() {
		t.Fatal("in-window file browser did not open")
	}
	_ = mustDialogLayout(t, win, root, "fb_list")

	win.DialogDismiss()
	root = win.TestRender(nil)
	if !win.DialogIsVisible() {
		t.Fatal("recording picker did not reopen after cancel")
	}
	if len(win.ResolveID("fb_list")) != 0 {
		t.Fatal("file browser should be closed after cancel")
	}
	_ = mustDialogLayout(t, win, root, "recording-pick-file")

	ids = win.ResolveID("recording-item-0")
	if len(ids) == 0 {
		t.Fatal("restored picker should list recent recordings")
	}
	if err := win.TestClick(ids[0]); err != nil {
		t.Fatal(err)
	}
	if picker.selected != path {
		t.Fatalf("selected = %q, want %q", picker.selected, path)
	}
	if len(win.ResolveID("recording-pick-play")) == 0 {
		t.Fatal("play button should remain available after selecting a recording")
	}
}

func TestRecordingPickerNotRestoredOverNewDialog(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)
	c := &Controller{}
	picker := &recordingPickerState{tabID: "tab-1", dir: t.TempDir()}
	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  760,
		Height: 620,
		OnInit: func(w *gui.Window) {
			w.SetView(func(*gui.Window) gui.View {
				return gui.Label("base", gui.CurrentTheme().TextStyleBody)
			})
			c.showRecordingPickerDialog(w, picker)
		},
	})

	win.TestRender(nil)
	ids := win.ResolveID("recording-pick-file")
	if len(ids) == 0 {
		t.Fatal("recording picker file button not found")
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
	if len(win.ResolveID("recording-pick-file")) != 0 {
		t.Fatal("recording picker should not replace a newer dialog")
	}
}

func TestIsReplayProtocol(t *testing.T) {
	if !IsReplayProtocol(termio.ProtocolReplay) {
		t.Fatal("ProtocolReplay should be replay")
	}
	if IsReplayProtocol(termio.ProtocolSSH) || IsReplayProtocol(termio.ProtocolSerial) {
		t.Fatal("dialable protocols must not be replay")
	}
	if _, ok := termio.ParseProtocol(string(termio.ProtocolReplay)); ok {
		t.Fatal("replay must not parse as a dialable protocol")
	}
}
