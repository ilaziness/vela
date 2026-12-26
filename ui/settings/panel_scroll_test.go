package settings

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"

	"github.com/ilaziness/vela/internal/config"
	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/internal/sync"
)

func TestFormPanelScrollsVertically(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)
	st := &State{loaded: true}
	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  960,
		Height: 360,
		State:  st,
		OnInit: func(w *gui.Window) {
			w.SetView(func(w *gui.Window) gui.View {
				return panelGeneral(&Deps{}, gui.State[State](w))
			})
		},
	})
	_ = win.TestRender(nil)
	png := filepath.Join(t.TempDir(), "settings-scroll.png")
	if err := soft.RenderToPNG(win, 2, png); err != nil {
		t.Fatal(err)
	}

	ids := win.ResolveID("settings-scroll-" + navGeneral)
	if len(ids) == 0 {
		t.Fatal("scroll container id missing")
	}
	scrollID := ids[0]
	win.ScrollVerticalTo(scrollID, -100000)
	root := win.TestRender(nil)
	x, y, err := win.TestScrollOffset(scrollID)
	if err != nil {
		t.Fatal(err)
	}
	if y >= 0 {
		t.Fatalf("vertical scroll offset=%v, want negative (content overflows viewport)", y)
	}
	if x != 0 {
		t.Fatalf("horizontal scroll offset=%v, want 0", x)
	}
	save := mustFind(t, win, root, "settings-general-save")
	if save.Shape.Y < 0 || save.Shape.Y+save.Shape.Height > 360 {
		t.Fatalf("save button not visible after scrolling to bottom: y=%.1f h=%.1f",
			save.Shape.Y, save.Shape.Height)
	}
}

func TestSyncPanelScrollsWithBoundedBackupTable(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)
	cfg := &config.Config{General: config.GeneralConfig{UserDataDir: t.TempDir()}}
	cfg.Sync.Provider = sync.ProviderS3
	cfg.Sync.S3 = sync.S3Config{
		Endpoint:           "https://example.invalid",
		Region:             "us-east-1",
		Bucket:             "backups",
		AccessKey:          "ak",
		SecretKeyEncrypted: "enc",
	}
	d := &Deps{Store: &config.Store{Config: cfg}}
	st := &State{loaded: true, Sync: cfg.Sync}
	for i := 0; i < 30; i++ {
		st.SyncBackups = append(st.SyncBackups, sync.BackupInfo{
			Name:      fmt.Sprintf("backup-%02d.vela", i),
			FileSize:  1024,
			CreatedAt: time.Now(),
		})
	}
	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  960,
		Height: 480,
		State:  st,
		OnInit: func(w *gui.Window) {
			w.SetView(func(w *gui.Window) gui.View {
				return panelSync(w, d, gui.State[State](w))
			})
		},
	})
	_ = win.TestRender(nil)

	scrollID := mustEffectiveID(t, win, "settings-scroll-"+navSync)
	win.ScrollVerticalTo(scrollID, -100000)
	root := win.TestRender(nil)
	_, y, err := win.TestScrollOffset(scrollID)
	if err != nil {
		t.Fatal(err)
	}
	if y >= 0 {
		t.Fatalf("sync panel vertical scroll offset=%v, want negative", y)
	}
	table := mustFind(t, win, root, "settings-sync-backups-table")
	maxH := float32(480) * 0.4
	if table.Shape.Height <= 0 || table.Shape.Height > maxH+1 {
		t.Fatalf("backup table height=%.1f, want (0, %.1f]", table.Shape.Height, maxH)
	}
}

// mustEffectiveID resolves a leaf ID to its effective, possibly scoped form.
func mustEffectiveID(t *testing.T, win *gui.Window, leaf string) string {
	t.Helper()
	ids := win.ResolveID(leaf)
	if len(ids) == 0 {
		t.Fatalf("ResolveID(%q) empty", leaf)
	}
	return ids[0]
}

// scopedChild composes a child ID under a resolved owner's effective ID.
func scopedChild(t *testing.T, win *gui.Window, owner string, parts ...string) string {
	t.Helper()
	return gui.ScopeID(mustEffectiveID(t, win, owner), parts...)
}
