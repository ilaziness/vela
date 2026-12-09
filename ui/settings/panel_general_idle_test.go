package settings

import (
	"path/filepath"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"

	"github.com/ilaziness/vela/internal/config"
	"github.com/ilaziness/vela/internal/i18n"
)

func TestGeneralPanelIdleLockRows(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)
	st := &State{
		loaded: true,
		General: config.GeneralConfig{
			UserDataDir:     t.TempDir(),
			Theme:           "dark",
			IdleLock:        true,
			IdleLockMinutes: 15,
			FontSize:        14,
			AutoCheckUpdate: true,
		},
	}
	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  960,
		Height: 720,
		State:  st,
		OnInit: func(w *gui.Window) {
			w.SetView(func(w *gui.Window) gui.View {
				return panelGeneral(&Deps{}, gui.State[State](w))
			})
		},
	})
	png := filepath.Join(t.TempDir(), "general-idle.png")
	if err := soft.RenderToPNG(win, 2, png); err != nil {
		t.Fatal(err)
	}
	root := win.TestRender(nil)
	for _, leaf := range []string{"settings-idle-lock", "settings-idle-lock-minutes", "settings-frameless"} {
		ids := win.ResolveID(leaf)
		if len(ids) == 0 {
			t.Fatalf("missing id %s", leaf)
		}
		ly, ok := root.FindByID(ids[0])
		if !ok || ly.Shape == nil {
			t.Fatalf("%s not in layout", leaf)
		}
		t.Logf("%s x=%.1f y=%.1f w=%.1f h=%.1f", leaf,
			ly.Shape.X, ly.Shape.Y, ly.Shape.Width, ly.Shape.Height)
	}
	lockIDs := win.ResolveID("settings-idle-lock")
	frameIDs := win.ResolveID("settings-frameless")
	lockLy, _ := root.FindByID(lockIDs[0])
	frameLy, _ := root.FindByID(frameIDs[0])
	if lockLy.Shape.Y >= frameLy.Shape.Y {
		t.Fatalf("idle lock y=%.1f should be above frameless y=%.1f",
			lockLy.Shape.Y, frameLy.Shape.Y)
	}
}
