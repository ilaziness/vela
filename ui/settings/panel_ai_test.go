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

func TestAIGeneralBodyLayoutAndAddProvider(t *testing.T) {
	i18n.SetLanguage("zh-CN")
	store := &config.Store{
		Config: &config.Config{
			General: config.GeneralConfig{UserDataDir: t.TempDir()},
			AI: ai.Config{
				Enabled:         true,
				Temperature:     0.5,
				MaxTokens:       2048,
				EchoSSHCommands: true,
				Providers: []ai.ProviderConfig{
					{ID: "p1", Provider: ai.ProviderOpenAI, Model: "gpt-4o"},
				},
			},
		},
	}
	deps := &Deps{Store: store}
	st := &State{
		ActiveNav: navAI,
		AITab:     aiTabGeneral,
		AI:        store.Config.AI,
		AIProviders: []AIProviderDraft{
			{Config: store.Config.AI.Providers[0]},
		},
		loaded: true,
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

	png := filepath.Join(t.TempDir(), "settings-ai.png")
	if err := soft.RenderToPNG(win, 2, png); err != nil {
		t.Fatal(err)
	}
	root := win.TestRender(nil)
	order := []string{
		"settings-ai-enable",
		"settings-ai-temp",
		"settings-ai-tokens",
		"settings-ai-echo",
		"settings-ai-save",
		"settings-ai-provider-add",
		"settings-ai-provider-row-0",
	}
	var prevY float32 = -1
	for _, leaf := range order {
		ids := win.ResolveID(leaf)
		if len(ids) == 0 {
			t.Fatalf("missing control %s", leaf)
		}
		ly, ok := root.FindByID(ids[0])
		if !ok {
			t.Fatalf("layout missing %s", ids[0])
		}
		if ly.Shape.Y <= prevY {
			t.Fatalf("%s Y=%.1f should be below previous Y=%.1f", leaf, ly.Shape.Y, prevY)
		}
		prevY = ly.Shape.Y
	}

	assertAITabsOnOneRow(t, win, root)

	// The tab bar switches the section body: 工具 shows two collapsed
	// accordion cards instead of 常规's fields.
	if err := win.TestClick(scopedChild(t, win, "settings-ai-tabs", "tab", aiTabTools)); err != nil {
		t.Fatal(err)
	}
	if st.AITab != aiTabTools {
		t.Fatalf("AITab = %q, want %q", st.AITab, aiTabTools)
	}
	root = win.TestRender(nil)
	var prevHeadY float32 = -1
	for _, key := range []string{"filesystem", tool.WebSearch} {
		ly := mustFind(t, win, root, scopedChild(t, win, "settings-ai-tool-"+key, "head"))
		if ly.Shape.Y <= prevHeadY {
			t.Fatalf("%s tool panel head Y=%.1f should be below %.1f", key, ly.Shape.Y, prevHeadY)
		}
		prevHeadY = ly.Shape.Y
	}
	if ids := win.ResolveID("settings-ai-add-dir"); len(ids) != 0 {
		t.Fatal("tool panels start collapsed, so the filesystem body must not lay out")
	}
	if ids := win.ResolveID("settings-ai-search"); len(ids) != 0 {
		t.Fatal("tool panels start collapsed, so the search body must not lay out")
	}
	if ids := win.ResolveID("settings-ai-temp"); len(ids) != 0 {
		t.Fatal("general body should be gone after switching tabs")
	}

	// A header click opens its card and brings the body controls back.
	if err := win.TestClick(scopedChild(t, win, "settings-ai-tool-filesystem", "head")); err != nil {
		t.Fatal(err)
	}
	if card := st.AIToolCards["filesystem"]; card == nil || !card.Open {
		t.Fatalf("filesystem panel did not open: %+v", st.AIToolCards["filesystem"])
	}
	root = win.TestRender(nil)
	if ids := win.ResolveID("settings-ai-add-dir"); len(ids) == 0 {
		t.Fatal("expected filesystem body controls after expanding the card")
	} else if _, ok := root.FindByID(ids[0]); !ok {
		t.Fatal("expanded filesystem body not laid out")
	}
	if err := win.TestClick(scopedChild(t, win, "settings-ai-tool-"+tool.WebSearch, "head")); err != nil {
		t.Fatal(err)
	}
	_ = win.TestRender(nil)
	for _, leaf := range []string{"settings-ai-search", "settings-ai-search-key"} {
		if ids := win.ResolveID(leaf); len(ids) == 0 {
			t.Fatalf("expected %s after expanding the search card", leaf)
		}
	}

	if err := win.TestClick(scopedChild(t, win, "settings-ai-tabs", "tab", aiTabGeneral)); err != nil {
		t.Fatal(err)
	}
	if st.AITab != aiTabGeneral {
		t.Fatalf("AITab = %q, want %q", st.AITab, aiTabGeneral)
	}

	if err := win.TestClick(mustEffectiveID(t, win, "settings-ai-provider-add")); err != nil {
		t.Fatal(err)
	}
	if len(st.AIProviders) != 2 || !st.AIProviders[1].Expanded || !st.AIProviders[1].IsNew {
		t.Fatalf("expected second expanded new provider row, got %+v", st.AIProviders)
	}
	root = win.TestRender(nil)
	if ids := win.ResolveID("settings-ai-provider-save-1"); len(ids) == 0 {
		t.Fatal("expected save button on expanded new provider row")
	} else if _, ok := root.FindByID(ids[0]); !ok {
		t.Fatal("expanded provider save button not laid out")
	}
}

// assertAITabsOnOneRow checks the panel switches sections with a TabBar:
// every tab sits on the bar's row, left to right, above the body.
func assertAITabsOnOneRow(t *testing.T, win *gui.Window, root *gui.Layout) {
	t.Helper()
	barIDs := win.ResolveID("settings-ai-tabs")
	if len(barIDs) == 0 {
		t.Fatal("missing AI tab bar")
	}
	bar, ok := root.FindByID(barIDs[0])
	if !ok {
		t.Fatalf("AI tab bar %s not laid out", barIDs[0])
	}
	prevX := bar.Shape.X - 1
	for _, tab := range []string{aiTabGeneral, aiTabTools, aiTabMCP, aiTabMCPServer, aiTabSkills} {
		ids := win.ResolveID(scopedChild(t, win, "settings-ai-tabs", "tab", tab))
		if len(ids) == 0 {
			t.Fatalf("missing tab %s", tab)
		}
		ly, ok := root.FindByID(ids[0])
		if !ok {
			t.Fatalf("tab %s not laid out", tab)
		}
		if ly.Shape.Y != bar.Shape.Y {
			t.Fatalf("tab %s Y=%.1f, want bar row Y=%.1f", tab, ly.Shape.Y, bar.Shape.Y)
		}
		if ly.Shape.X <= prevX {
			t.Fatalf("tab %s X=%.1f should follow previous X=%.1f", tab, ly.Shape.X, prevX)
		}
		prevX = ly.Shape.X
	}
}
