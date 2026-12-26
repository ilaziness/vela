package settings

import (
	"path/filepath"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"

	"github.com/ilaziness/vela/internal/ai"
	"github.com/ilaziness/vela/internal/ai/tool"
	"github.com/ilaziness/vela/internal/config"
	"github.com/ilaziness/vela/internal/i18n"
)

// toolPanelWindow lays out the tools tab with one allowed directory, so the
// filesystem body has content to measure while it expands.
func toolPanelWindow(t *testing.T) (*gui.Window, *State) {
	t.Helper()
	i18n.SetLanguage("zh-CN")
	store := &config.Store{Config: &config.Config{
		General: config.GeneralConfig{UserDataDir: t.TempDir()},
		AI: ai.Config{
			Filesystem: ai.FileSystemConfig{AllowedDirs: []string{`D:\git_repo\github`}},
		},
	}}
	deps := &Deps{Store: store}
	st := &State{ActiveNav: navAI, AITab: aiTabTools, AI: store.Config.AI, loaded: true}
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
	png := filepath.Join(t.TempDir(), "settings-ai-tools.png")
	if err := soft.RenderToPNG(win, 2, png); err != nil {
		t.Fatal(err)
	}
	return win, st
}

// The tools tab is two accordion cards: collapsed by default, stacked above
// the save button, and growing with an eased clip when a header is clicked.
func TestAIToolsPanelsAccordion(t *testing.T) {
	win, st := toolPanelWindow(t)
	root := win.TestRender(nil)

	fsPanel := "settings-ai-tool-filesystem"
	webPanel := "settings-ai-tool-" + tool.WebSearch
	fsHead := mustFind(t, win, root, scopedChild(t, win, fsPanel, "head"))
	webHead := mustFind(t, win, root, scopedChild(t, win, webPanel, "head"))
	if fsHead.Shape.X != webHead.Shape.X || fsHead.Shape.Width != webHead.Shape.Width {
		t.Fatalf("panel heads misaligned: filesystem x=%.1f w=%.1f, search x=%.1f w=%.1f",
			fsHead.Shape.X, fsHead.Shape.Width, webHead.Shape.X, webHead.Shape.Width)
	}
	// Both panels span the content pane, like the tab bar above them.
	bar := mustFind(t, win, root, "settings-ai-tabs")
	for _, panel := range []string{fsPanel, webPanel} {
		if w := mustFind(t, win, root, panel).Shape.Width; w != bar.Shape.Width {
			t.Fatalf("%s width=%.1f, want the content width %.1f", panel, w, bar.Shape.Width)
		}
	}
	if webHead.Shape.Y <= fsHead.Shape.Y {
		t.Fatalf("search head Y=%.1f should sit below filesystem Y=%.1f", webHead.Shape.Y, fsHead.Shape.Y)
	}
	save := mustFind(t, win, root, "settings-ai-tools-save")
	if save.Shape.Y <= webHead.Shape.Y {
		t.Fatalf("save Y=%.1f should sit below the search head Y=%.1f", save.Shape.Y, webHead.Shape.Y)
	}

	// Both cards start collapsed: neither body exists in the layout tree.
	for _, key := range []string{"filesystem", tool.WebSearch} {
		if ids := win.ResolveID("settings-ai-tool-" + key + "-body"); len(ids) != 0 {
			t.Fatalf("%s body laid out while the card is collapsed", key)
		}
	}
	collapsed := mustFind(t, win, root, fsPanel).Shape.Height

	// Opening measures the body on the first frame while the clip keeps the
	// card closed, so it does not flash open before the tween starts.
	if err := win.TestClick(scopedChild(t, win, fsPanel, "head")); err != nil {
		t.Fatal(err)
	}
	card := st.AIToolCards["filesystem"]
	if card == nil || !card.Open {
		t.Fatalf("filesystem card did not open: %+v", card)
	}
	// The header is a mouse target: it must not take focus, otherwise the
	// focus ring stays painted around it after the click.
	for _, id := range win.ResolveID(scopedChild(t, win, fsPanel, "head")) {
		if win.FocusID() == id {
			t.Fatal("panel header took focus after the click")
		}
	}
	if !win.HasAnimation("settings-ai-accordion-filesystem") {
		t.Fatal("header click did not start the accordion tween")
	}
	root = win.TestRender(nil)
	if card.Height <= 0 {
		t.Fatal("body height was not measured")
	}
	if h := mustFind(t, win, root, fsPanel).Shape.Height; h > collapsed+8 {
		t.Fatalf("first frame h=%.1f, want to stay near the collapsed card %.1f", h, collapsed)
	}

	// Mid-tween: the card sits between the two heights and the body is
	// clipped, so its content cannot paint outside the card.
	card.Progress = 0.5
	root = win.TestRender(nil)
	half := mustFind(t, win, root, fsPanel).Shape.Height
	halfBody := mustFind(t, win, root, fsPanel+"-body").Shape.Height
	if half <= collapsed+1 || half >= collapsed+card.Height {
		t.Fatalf("mid h=%.1f, want between %.1f and %.1f", half, collapsed, collapsed+card.Height)
	}
	if halfBody >= card.Height {
		t.Fatalf("mid body h=%.1f, want clipped below %.1f", halfBody, card.Height)
	}

	// Settled open: the clip is gone and the card keeps the full body.
	win.AnimationRemove("settings-ai-accordion-filesystem")
	card.Progress = 1
	root = win.TestRender(nil)
	open := mustFind(t, win, root, fsPanel).Shape.Height
	openBody := mustFind(t, win, root, fsPanel+"-body").Shape.Height
	if openBody < card.Height-1 {
		t.Fatalf("open body h=%.1f, want the measured %.1f", openBody, card.Height)
	}
	if open < collapsed+card.Height-2 {
		t.Fatalf("open h=%.1f, want collapsed %.1f plus body %.1f", open, collapsed, card.Height)
	}

	// Collapsing eases back to the header row and drops the body.
	if err := win.TestClick(scopedChild(t, win, fsPanel, "head")); err != nil {
		t.Fatal(err)
	}
	if card.Open {
		t.Fatal("second click did not close the card")
	}
	win.AnimationRemove("settings-ai-accordion-filesystem")
	card.Progress = 0
	root = win.TestRender(nil)
	if got := mustFind(t, win, root, fsPanel).Shape.Height; got != collapsed {
		t.Fatalf("re-collapsed h=%.1f, want %.1f", got, collapsed)
	}
	if ids := win.ResolveID(fsPanel + "-body"); len(ids) != 0 {
		t.Fatal("collapsed card still lays out its body")
	}
}
