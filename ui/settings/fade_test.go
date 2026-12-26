package settings

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"

	"github.com/ilaziness/vela/internal/config"
	"github.com/ilaziness/vela/internal/i18n"
)

// fadeTestDeps is the minimal Deps for panels that only read drafts.
func fadeTestDeps(t *testing.T) *Deps {
	t.Helper()
	return &Deps{Store: &config.Store{Config: &config.Config{}}}
}

// TestNavSwitchFadesContent guards the settings nav fade: the switched-in
// panel starts transparent and settles at full opacity after the shared
// fade duration, with the content actually replaced.
func TestNavSwitchFadesContent(t *testing.T) {
	i18n.SetLanguage("en")
	deps := fadeTestDeps(t)
	st := &State{loaded: true, ActiveNav: navGeneral}
	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  960,
		Height: 720,
		State:  st,
		OnInit: func(w *gui.Window) {
			w.SetView(func(win *gui.Window) gui.View {
				return Root(win, deps)
			})
		},
	})

	_ = win.TestRender(nil)
	// The first paint fades in too; settle it before measuring the switch.
	win.TestStep(400 * time.Millisecond)
	root := win.TestRender(nil)
	if op := shapeOpacity(t, win, root, "settings-theme"); op < 0.999 {
		t.Fatalf("resting content opacity=%.2f, want 1", op)
	}

	navAboutIDs := win.ResolveID("settings-nav-about")
	if len(navAboutIDs) == 0 {
		t.Fatal("missing settings-nav-about")
	}
	// Freeze the clock first: TestClick settles frames without advancing
	// animation time, so the fade must not creep before the first step.
	win.TestStep(0)
	if err := win.TestClick(navAboutIDs[0]); err != nil {
		t.Fatal(err)
	}
	// The menu is a pure mouse target: a focused row would keep a blue ring.
	if win.FocusID() == navAboutIDs[0] {
		t.Fatal("nav item took focus; the clicked row keeps a focus ring")
	}
	if st.ActiveNav != navAbout {
		t.Fatalf("ActiveNav = %q, want %q", st.ActiveNav, navAbout)
	}
	root = win.TestRender(nil)
	if op := shapeOpacity(t, win, root, "settings-about-update"); op > 0.01 {
		t.Fatalf("switched-in content opacity=%.2f, want ~0", op)
	}
	// The fade is opacity only: the wrapper must not move the content.
	start := *mustFind(t, win, root, "settings-about-update").Shape

	win.TestStep(140 * time.Millisecond)
	root = win.TestRender(nil)
	op := shapeOpacity(t, win, root, "settings-about-update")
	t.Logf("mid-fade content opacity=%.2f", op)
	if op <= 0 || op >= 1 {
		t.Fatalf("mid-fade content opacity=%.2f, want between 0 and 1", op)
	}
	mid := mustFind(t, win, root, "settings-about-update").Shape
	t.Logf("content x=%.1f y=%.1f w=%.1f h=%.1f",
		mid.X, mid.Y, mid.Width, mid.Height)
	if mid.X != start.X || mid.Y != start.Y ||
		mid.Width != start.Width || mid.Height != start.Height {
		t.Fatalf("fade moved the content: start=%.1f,%.1f %.1fx%.1f mid=%.1f,%.1f %.1fx%.1f",
			start.X, start.Y, start.Width, start.Height,
			mid.X, mid.Y, mid.Width, mid.Height)
	}

	win.TestStep(400 * time.Millisecond)
	root = win.TestRender(nil)
	if op := shapeOpacity(t, win, root, "settings-about-update"); op < 0.999 {
		t.Fatalf("settled content opacity=%.2f, want 1", op)
	}
	// The wrapper is dropped once the fade settles; the content must not
	// jump when that happens.
	settled := mustFind(t, win, root, "settings-about-update").Shape
	if settled.X != start.X || settled.Y != start.Y ||
		settled.Width != start.Width || settled.Height != start.Height {
		t.Fatalf("settled content moved: fade=%.1f,%.1f %.1fx%.1f settled=%.1f,%.1f %.1fx%.1f",
			start.X, start.Y, start.Width, start.Height,
			settled.X, settled.Y, settled.Width, settled.Height)
	}

	// Preview for local inspection only (AGENTS §6); the geometry and
	// opacity assertions above are the regression guard.
	png := filepath.Join(t.TempDir(), "settings-nav-fade.png")
	if err := soft.RenderToPNG(win, 2, png); err != nil {
		t.Fatal(err)
	}
}

// TestAITabSwitchFadesBody guards the same fade on the AI panel's tab
// body: the tab bar stays opaque while the section body fades in.
func TestAITabSwitchFadesBody(t *testing.T) {
	i18n.SetLanguage("en")
	deps := fadeTestDeps(t)
	st := &State{
		loaded:    true,
		ActiveNav: navAI,
		AITab:     aiTabGeneral,
	}
	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  720,
		Height: 680,
		State:  st,
		OnInit: func(w *gui.Window) {
			w.SetView(func(win *gui.Window) gui.View {
				return panelAI(win, deps, gui.State[State](win))
			})
		},
	})

	_ = win.TestRender(nil)
	// The first paint fades in too; settle it before measuring the switch.
	win.TestStep(400 * time.Millisecond)
	root := win.TestRender(nil)
	if op := shapeOpacity(t, win, root, "settings-ai-temp"); op < 0.999 {
		t.Fatalf("resting body opacity=%.2f, want 1", op)
	}

	win.TestStep(0)
	if err := win.TestClick(scopedChild(t, win, "settings-ai-tabs", "tab", aiTabTools)); err != nil {
		t.Fatal(err)
	}
	if st.AITab != aiTabTools {
		t.Fatalf("AITab = %q, want %q", st.AITab, aiTabTools)
	}
	root = win.TestRender(nil)
	if op := shapeOpacity(t, win, root, "settings-ai-tools-save"); op > 0.01 {
		t.Fatalf("switched-in body opacity=%.2f, want ~0", op)
	}
	if op := shapeOpacity(t, win, root, "settings-ai-tabs"); op < 0.999 {
		t.Fatalf("tab bar opacity=%.2f, want 1 (only the body fades)", op)
	}

	win.TestStep(140 * time.Millisecond)
	root = win.TestRender(nil)
	op := shapeOpacity(t, win, root, "settings-ai-tools-save")
	if op <= 0 || op >= 1 {
		t.Fatalf("mid-fade body opacity=%.2f, want between 0 and 1", op)
	}

	win.TestStep(400 * time.Millisecond)
	root = win.TestRender(nil)
	if op := shapeOpacity(t, win, root, "settings-ai-tools-save"); op < 0.999 {
		t.Fatalf("settled body opacity=%.2f, want 1", op)
	}
}

// shapeOpacity resolves leaf and returns the laid-out shape's opacity.
func shapeOpacity(t *testing.T, win *gui.Window, root *gui.Layout, leaf string) float32 {
	t.Helper()
	return mustFind(t, win, root, leaf).Shape.Opacity
}

// TestAIBodyYieldsToNavFade guards the nested-fade rule: while the outer
// settings body fade runs, the AI tab body must not start its own fade,
// because the two opacities would multiply and darken the panel.
func TestAIBodyYieldsToNavFade(t *testing.T) {
	i18n.SetLanguage("en")
	deps := fadeTestDeps(t)
	st := &State{loaded: true, ActiveNav: navAI, AITab: aiTabGeneral, AITabKey: aiTabGeneral}
	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  720,
		Height: 680,
		State:  st,
		OnInit: func(w *gui.Window) {
			w.SetView(func(win *gui.Window) gui.View {
				return panelAI(win, deps, gui.State[State](win))
			})
		},
	})
	_ = win.TestRender(nil)

	// Simulate the settings nav fade still running.
	win.AnimationAdd(&gui.TweenAnimation{
		AnimID:   navFadeAnimID,
		From:     0,
		To:       1,
		Duration: time.Second,
		OnValue:  func(v float32, _ *gui.Window) { st.NavFade = v },
	})
	win.TestStep(0)
	if err := win.TestClick(scopedChild(t, win, "settings-ai-tabs", "tab", aiTabTools)); err != nil {
		t.Fatal(err)
	}
	if win.HasAnimation(aiTabFadeAnimID) {
		t.Fatal("AI body stacked its fade on the running nav fade")
	}
	root := win.TestRender(nil)
	if op := shapeOpacity(t, win, root, "settings-ai-tools-save"); op < 0.999 {
		t.Fatalf("AI body opacity=%.2f, want 1 while the nav fade runs", op)
	}
}
