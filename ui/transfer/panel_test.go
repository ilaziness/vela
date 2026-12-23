package transferui

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"
	"go.uber.org/zap"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/internal/transfer"
	"github.com/ilaziness/vela/ui/app"
	"github.com/ilaziness/vela/ui/layout"
)

func TestTransferPanelHorizontalPadding(t *testing.T) {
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
				return TransferPanel(ctrl, tab)
			})
		},
	})
	png := filepath.Join(t.TempDir(), "transfer-pad.png")
	if err := soft.RenderToPNG(win, 2, png); err != nil {
		t.Fatal(err)
	}

	root := win.TestRender(nil)
	panel := mustFind(t, win, root, "transfer-panel-tab1")
	title := mustFind(t, win, root, "transfer-title-tab1")
	clearFinished := mustFind(t, win, root, "transfer-clear-finished")
	clearFailed := mustFind(t, win, root, "transfer-clear-failed")

	left := title.Shape.X - panel.Shape.X
	right := (panel.Shape.X + panel.Shape.Width) - (clearFailed.Shape.X + clearFailed.Shape.Width)
	t.Logf("title left=%.1f clear-failed right=%.1f finished.w=%.1f failed.w=%.1f",
		left, right, clearFinished.Shape.Width, clearFailed.Shape.Width)
	if math.Abs(float64(left-right)) > 2 {
		t.Fatalf("header content L/R padding mismatch: left=%.1f right=%.1f", left, right)
	}
	if left < 6 {
		t.Fatalf("header left padding too small: %.1f", left)
	}
	gap := clearFailed.Shape.X - (clearFinished.Shape.X + clearFinished.Shape.Width)
	t.Logf("header button gap=%.1f", gap)
	if gap > 12 {
		t.Fatalf("header buttons too far apart: gap=%.1f", gap)
	}
}

func TestTransferRowProgressBarWidth(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)

	tab := &app.Tab{ID: "tab1", SessID: "sess1"}
	ctrl := &app.Controller{}
	p := transfer.ProgressData{
		ID:           "t1",
		TransferType: transfer.TypeDownload,
		RemoteFile:   "/home/test/wiztree.rar",
		LocalFile:    `D:\Backup\wiztree.rar`,
		TotalSize:    100,
		Transferred:  80,
		Done:         true,
	}

	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  400,
		Height: 120,
		State:  &app.State{},
		OnInit: func(w *gui.Window) {
			ctrl.SetWindow(w)
			w.SetView(func(w *gui.Window) gui.View {
				return gui.Column(layout.Flush(gui.ContainerCfg{
					ID:      "transfer-row-wrap",
					Sizing:  gui.FixedFit,
					Width:   transferPanelWidth,
					Padding: gui.NewPadding(0, transferPadH, 0, transferPadH),
					Content: []gui.View{transferRow(ctrl, tab, p, 0)},
				}))
			})
		},
	})
	png := filepath.Join(t.TempDir(), "transfer-row.png")
	if err := soft.RenderToPNG(win, 2, png); err != nil {
		t.Fatal(err)
	}

	root := win.TestRender(nil)
	wrap := mustFind(t, win, root, "transfer-row-wrap")
	row := mustFind(t, win, root, "transfer-t0")
	bar := mustFind(t, win, root, "transfer-t0-bar")

	left := row.Shape.X - wrap.Shape.X
	right := (wrap.Shape.X + wrap.Shape.Width) - (row.Shape.X + row.Shape.Width)
	t.Logf("row left=%.1f right=%.1f bar=%.1f row=%.1f", left, right, bar.Shape.Width, row.Shape.Width)
	if math.Abs(float64(left-right)) > 1 {
		t.Fatalf("row L/R padding mismatch: left=%.1f right=%.1f", left, right)
	}
	if math.Abs(float64(left-transferPadH)) > 1 {
		t.Fatalf("row left pad=%.1f, want ~%.1f", left, transferPadH)
	}
	if bar.Shape.Width < row.Shape.Width*0.9 {
		t.Fatalf("progress bar too narrow: bar=%.1f row=%.1f", bar.Shape.Width, row.Shape.Width)
	}
}

func TestTransferProgressRequestsFrame(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)

	st := &app.State{
		ActiveTab: "tab1",
		Tabs:      []app.Tab{{ID: "tab1", Kind: app.TabSession, SessID: "sess1"}},
	}
	tab := st.TabByID("tab1")
	ctrl := app.NewController(nil, nil, zap.NewNop())

	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  400,
		Height: 240,
		State:  st,
		OnInit: func(w *gui.Window) {
			ctrl.SetWindow(w)
			w.SetView(func(w *gui.Window) gui.View {
				return TransferPanel(ctrl, tab)
			})
		},
	})
	win.TestRender(nil)

	ctrl.OnTransferProgress(transfer.ProgressData{
		ID:           "t1",
		SessionID:    "sess1",
		TransferType: transfer.TypeDownload,
		RemoteFile:   "/remote/file.bin",
		LocalFile:    "/local/file.bin",
		TotalSize:    100,
		Transferred:  25,
		Rate:         1024,
	})
	if !win.TestStep(0) {
		t.Fatal("transfer progress did not request a redraw")
	}

	root := win.TestRender(nil)
	mustFind(t, win, root, "transfer-t0")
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
