package agent

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"
	"go.uber.org/zap"

	"github.com/ilaziness/vela/internal/agent"
	"github.com/ilaziness/vela/internal/ai"
	"github.com/ilaziness/vela/internal/config"
	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/ui/agent/model"
	"github.com/ilaziness/vela/ui/app"
	keybindui "github.com/ilaziness/vela/ui/keybind"
	"github.com/ilaziness/vela/ui/layout"
)

func TestComposerModeSwitchGeometry(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)
	t.Cleanup(func() { i18n.SetLanguage(i18n.LangEn) })

	for _, width := range []int{420, 220} {
		t.Run(widthName(width), func(t *testing.T) {
			st, ctrl, _ := readyComposer(t)
			win := renderComposer(t, st, ctrl, width, 240, "agent-mode-"+widthName(width)+".png")
			root := win.TestRender(nil)
			attach := mustFindByLeaf(t, win, root, "agent-attach")
			trigger := mustFindByLeaf(t, win, root, "agent-mode-trigger")
			send := mustFindByLeaf(t, win, root, "agent-send")
			actions := mustFindByLeaf(t, win, root, "agent-composer-actions")

			t.Logf("width=%d attach x=%.1f cx=%.1f trigger x=%.1f cx=%.1f w=%.1f send x=%.1f cx=%.1f actions h=%.1f attach h=%.1f",
				width,
				attach.Shape.X, centerX(attach),
				trigger.Shape.X, centerX(trigger), trigger.Shape.Width,
				send.Shape.X, centerX(send),
				actions.Shape.Height, attach.Shape.Height)

			if !(centerX(trigger) > centerX(attach) && centerX(trigger) < centerX(send)) {
				t.Fatalf("trigger center %.1f not between attach %.1f and send %.1f",
					centerX(trigger), centerX(attach), centerX(send))
			}
			// Compact attach (PadVH 4,4): theme ghost ~12px L/R made this ~38+.
			if attach.Shape.Width > 28 {
				t.Fatalf("attach too wide: w=%.1f, want compact ≤ 28", attach.Shape.Width)
			}
			gap := trigger.Shape.X - (attach.Shape.X + attach.Shape.Width)
			if gap < 0 || gap > 4 {
				t.Fatalf("attach→mode gap = %.1f, want 0..4", gap)
			}
			if trigger.Shape.Width < 24 {
				t.Fatalf("trigger not clickable: w=%.1f", trigger.Shape.Width)
			}
			// Wide composer: trigger must stay content-sized, not FillFit to MaxWidth 96.
			if width >= 300 && trigger.Shape.Width >= 70 {
				t.Fatalf("wide trigger too wide: w=%.1f, want content-sized < 70", trigger.Shape.Width)
			}
			if send.Shape.X+send.Shape.Width > float32(width)+1 || attach.Shape.X < 0 {
				t.Fatalf("attach or send outside the row: attach x=%.1f send right=%.1f width=%d",
					attach.Shape.X, send.Shape.X+send.Shape.Width, width)
			}
			// One action row: height stays within a line of the attach button.
			if actions.Shape.Height > attach.Shape.Height+8 {
				t.Fatalf("action row wrapped: actions h=%.1f attach h=%.1f", actions.Shape.Height, attach.Shape.Height)
			}
			if abs32(centerY(trigger)-centerY(attach)) > 4 || abs32(centerY(trigger)-centerY(send)) > 4 {
				t.Fatalf("trigger not vertically aligned: trigger cy=%.1f attach cy=%.1f send cy=%.1f",
					centerY(trigger), centerY(attach), centerY(send))
			}
			if triggerLabel := triggerText(t, trigger); triggerLabel != i18n.T("ai.mode.ask") {
				t.Fatalf("default trigger label = %q, want Ask", triggerLabel)
			}
		})
	}
}

func TestComposerFrameGeometry(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)
	t.Cleanup(func() { i18n.SetLanguage(i18n.LangEn) })

	cases := []struct {
		width int
		draft string
	}{
		{width: 420},
		{width: 420, draft: "多行草稿"},
		{width: 220},
		{width: 220, draft: "多行草稿"},
	}
	for _, tc := range cases {
		name := widthName(tc.width)
		if tc.draft == "" {
			name += "-empty"
		}
		t.Run(name, func(t *testing.T) {
			st, ctrl, _ := readyComposer(t)
			st.AgentDraft = tc.draft
			win := renderComposer(t, st, ctrl, tc.width, 240, "agent-frame-"+name+".png")
			root := win.TestRender(nil)
			box := mustFindByLeaf(t, win, root, "agent-composer-box")
			field := mustFindByLeaf(t, win, root, "agent-composer")
			actions := mustFindByLeaf(t, win, root, "agent-composer-actions")

			t.Logf("width=%d draft=%q box x=%.1f y=%.1f w=%.1f h=%.1f field x=%.1f y=%.1f w=%.1f h=%.1f actions y=%.1f h=%.1f",
				tc.width, tc.draft, box.Shape.X, box.Shape.Y, box.Shape.Width, box.Shape.Height,
				field.Shape.X, field.Shape.Y, field.Shape.Width, field.Shape.Height,
				actions.Shape.Y, actions.Shape.Height)

			// The frame is the only outline: it draws a border, the draft
			// field inside it must not.
			if box.Shape.SizeBorder <= 0 {
				t.Fatalf("frame border width=%.1f, want the theme border", box.Shape.SizeBorder)
			}
			if field.Shape.SizeBorder != 0 {
				t.Fatalf("draft field border width=%.1f, want 0 (frame owns the outline)", field.Shape.SizeBorder)
			}

			// Field and actions both sit inside the frame, with the frame's
			// padding around them.
			boxRight := box.Shape.X + box.Shape.Width
			boxBottom := box.Shape.Y + box.Shape.Height
			if !(field.Shape.X > box.Shape.X && field.Shape.X+field.Shape.Width < boxRight) {
				t.Fatalf("field not inset in frame: field %.1f..%.1f frame %.1f..%.1f",
					field.Shape.X, field.Shape.X+field.Shape.Width, box.Shape.X, boxRight)
			}
			if field.Shape.Y <= box.Shape.Y {
				t.Fatalf("field y=%.1f not below frame top y=%.1f", field.Shape.Y, box.Shape.Y)
			}
			if actions.Shape.X < box.Shape.X || actions.Shape.Y+actions.Shape.Height > boxBottom+0.5 {
				t.Fatalf("actions row outside frame: actions %.1f,%.1f h=%.1f frame bottom=%.1f",
					actions.Shape.X, actions.Shape.Y, actions.Shape.Height, boxBottom)
			}
			if box.Shape.X < 0 || boxRight > float32(tc.width)+1 {
				t.Fatalf("frame overflows the composer: x=%.1f right=%.1f width=%d",
					box.Shape.X, boxRight, tc.width)
			}
		})
	}
}

func TestComposerFrameFocusBorder(t *testing.T) {
	i18n.SetLanguage(i18n.LangEn)
	th := gui.CurrentTheme()

	for _, width := range []int{420, 220} {
		t.Run(widthName(width), func(t *testing.T) {
			st, ctrl, _ := readyComposer(t)
			win := renderComposer(t, st, ctrl, width, 240, "agent-frame-focus-"+widthName(width)+".png")

			box := mustFindByLeaf(t, win, win.TestRender(nil), "agent-composer-box")
			if box.Shape.ColorBorder != th.ColorBorder {
				t.Fatalf("resting frame border=%v, want %v", box.Shape.ColorBorder, th.ColorBorder)
			}

			if err := win.TestFocus(mustResolve(t, win, "agent-composer")); err != nil {
				t.Fatal(err)
			}
			box = mustFindByLeaf(t, win, win.TestRender(nil), "agent-composer-box")
			if box.Shape.ColorBorder != th.ColorBorderFocus {
				t.Fatalf("focused frame border=%v, want %v", box.Shape.ColorBorder, th.ColorBorderFocus)
			}

			// Focus leaving the frame must restore the resting border.
			if err := win.TestFocus(mustResolve(t, win, "focus-other")); err != nil {
				t.Fatal(err)
			}
			box = mustFindByLeaf(t, win, win.TestRender(nil), "agent-composer-box")
			if box.Shape.ColorBorder != th.ColorBorder {
				t.Fatalf("border after blur=%v, want %v", box.Shape.ColorBorder, th.ColorBorder)
			}
		})
	}
}

func TestComposerFramePaddingFocus(t *testing.T) {
	i18n.SetLanguage(i18n.LangEn)
	st, ctrl, _ := readyComposer(t)
	win := renderComposer(t, st, ctrl, 420, 240, "agent-frame-padding.png")
	composerID := mustResolve(t, win, "agent-composer")
	box := mustFindByLeaf(t, win, win.TestRender(nil), "agent-composer-box")
	field := mustFindByLeaf(t, win, win.TestRender(nil), "agent-composer")

	// A point in the frame's left padding: inside the box, left of the field.
	// An unclaimed press there would clear focus instead of focusing the draft.
	x := box.Shape.X + 2
	y := box.Shape.Y + box.Shape.Height/2
	if x >= field.Shape.X {
		t.Fatalf("test point x=%.1f not left of the field x=%.1f", x, field.Shape.X)
	}
	t.Logf("box x=%.1f w=%.1f field x=%.1f press at %.1f,%.1f",
		box.Shape.X, box.Shape.Width, field.Shape.X, x, y)

	win.EventFn(&gui.Event{Type: gui.EventMouseDown, MouseButton: gui.MouseLeft, MouseX: x, MouseY: y})
	win.EventFn(&gui.Event{Type: gui.EventMouseUp, MouseButton: gui.MouseLeft, MouseX: x, MouseY: y})

	if got := win.FocusID(); got != composerID {
		t.Fatalf("press on frame padding focus=%q, want the draft %q", got, composerID)
	}
}

func TestComposerModeMenuOpenAndSelect(t *testing.T) {
	i18n.SetLanguage(i18n.LangEn)
	st, ctrl, store := readyComposer(t)
	st.AgentDraft = "keep me"
	st.AgentAttachments = []model.Attachment{{Filename: "a.txt", Path: "a.txt"}}
	st.AgentChat.AppendUser("hello", nil)
	win := renderComposer(t, st, ctrl, 420, 280, "agent-mode-menu.png")

	composerID := mustResolve(t, win, "agent-composer")
	if err := win.TestFocus(composerID); err != nil {
		t.Fatal(err)
	}
	if err := win.TestClick(mustResolve(t, win, "agent-mode-trigger")); err != nil {
		t.Fatal(err)
	}
	if !st.AgentModeMenuOpen {
		t.Fatal("trigger click did not open the mode menu")
	}
	if win.FocusID() != composerID {
		t.Fatalf("focus = %q, want %q", win.FocusID(), composerID)
	}

	root := win.TestRender(nil)
	menu := mustFindByLeaf(t, win, root, "agent-mode-menu")
	ask := mustFindByLeaf(t, win, root, "agent-mode-ask")
	agentBtn := mustFindByLeaf(t, win, root, "agent-mode-agent")
	t.Logf("menu w=%.1f ask w=%.1f agent w=%.1f", menu.Shape.Width, ask.Shape.Width, agentBtn.Shape.Width)
	if ask.Shape.Width < 24 || agentBtn.Shape.Width < 24 {
		t.Fatalf("menu items not clickable: ask w=%.1f agent w=%.1f", ask.Shape.Width, agentBtn.Shape.Width)
	}
	if got := triggerText(t, ask); got != i18n.T("ai.mode.ask") {
		t.Fatalf("ask label = %q, want %q", got, i18n.T("ai.mode.ask"))
	}
	if got := triggerText(t, agentBtn); got != i18n.T("ai.mode.agent") {
		t.Fatalf("agent label = %q, want %q", got, i18n.T("ai.mode.agent"))
	}
	if !ask.Shape.A11YState.Has(gui.AccessStateSelected) {
		t.Fatal("Ask should be selected by default")
	}
	if agentBtn.Shape.A11YState.Has(gui.AccessStateSelected) {
		t.Fatal("Agent should not be selected by default")
	}

	if err := win.TestClick(mustResolve(t, win, "agent-mode-agent")); err != nil {
		t.Fatal(err)
	}
	if st.AgentMode != app.AgentModeAgent {
		t.Fatalf("mode = %q, want agent", st.AgentMode)
	}
	if st.AgentModeMenuOpen {
		t.Fatal("menu stayed open after selecting Agent")
	}
	if st.AgentDraft != "keep me" || len(st.AgentAttachments) != 1 || len(st.AgentChat.Messages) != 1 {
		t.Fatalf("select cleared composer state: draft=%q atts=%d msgs=%d",
			st.AgentDraft, len(st.AgentAttachments), len(st.AgentChat.Messages))
	}
	if win.FocusID() != composerID {
		t.Fatalf("focus = %q, want %q", win.FocusID(), composerID)
	}
	root = win.TestRender(nil)
	trigger := mustFindByLeaf(t, win, root, "agent-mode-trigger")
	if got := triggerText(t, trigger); got != i18n.T("ai.mode.agent") {
		t.Fatalf("trigger label = %q, want Agent", got)
	}
	if store.AgentMode() != app.AgentModeAgent {
		t.Fatalf("persisted mode = %q, want agent", store.AgentMode())
	}

	// Toggle closed without changing mode.
	if err := win.TestClick(mustResolve(t, win, "agent-mode-trigger")); err != nil {
		t.Fatal(err)
	}
	if !st.AgentModeMenuOpen {
		t.Fatal("second trigger click should open the menu")
	}
	if err := win.TestClick(mustResolve(t, win, "agent-mode-trigger")); err != nil {
		t.Fatal(err)
	}
	if st.AgentModeMenuOpen {
		t.Fatal("third trigger click should close the menu")
	}
	if st.AgentMode != app.AgentModeAgent {
		t.Fatalf("toggle closed changed mode to %q", st.AgentMode)
	}

	// Generating: render must not clear AgentModeMenuOpen (BeginRun owns
	// that). The menu stays hidden and the disabled trigger cannot open it.
	st.AgentModeMenuOpen = true
	st.AgentChat.Running = true
	_ = win.TestRender(nil)
	if !st.AgentModeMenuOpen {
		t.Fatal("render must not clear AgentModeMenuOpen while running")
	}
	if len(win.ResolveID("agent-mode-menu")) != 0 {
		t.Fatal("mode menu must not render while running")
	}
	st.AgentModeMenuOpen = false
	_ = win.TestClick(mustResolve(t, win, "agent-mode-trigger"))
	if st.AgentModeMenuOpen {
		t.Fatal("menu opened while running")
	}
	if len(win.ResolveID("agent-mode-menu")) != 0 {
		t.Fatal("mode menu must stay hidden after click while running")
	}
	if st.AgentMode != app.AgentModeAgent {
		t.Fatalf("mode changed while running: %q", st.AgentMode)
	}
}

func TestComposerModeMenuDismissOutside(t *testing.T) {
	i18n.SetLanguage(i18n.LangEn)
	st, ctrl, _ := readyComposer(t)
	st.AgentMode = app.AgentModeAgent
	win := renderComposer(t, st, ctrl, 420, 280, "agent-mode-dismiss.png")

	if err := win.TestClick(mustResolve(t, win, "agent-mode-trigger")); err != nil {
		t.Fatal(err)
	}
	if !st.AgentModeMenuOpen {
		t.Fatal("menu did not open")
	}
	if len(win.ResolveID("agent-mode-menu-dismiss")) == 0 {
		t.Fatal("dismiss overlay missing while menu open")
	}

	// Click the composer (outside menu/trigger): overlay catches it.
	if err := win.TestClick(mustResolve(t, win, "agent-composer")); err != nil {
		t.Fatal(err)
	}
	if st.AgentModeMenuOpen {
		t.Fatal("outside click must close the mode menu")
	}
	if st.AgentMode != app.AgentModeAgent {
		t.Fatalf("outside dismiss changed mode to %q", st.AgentMode)
	}
	if len(win.ResolveID("agent-mode-menu")) != 0 {
		t.Fatal("mode menu still in the tree after dismiss")
	}
}

func TestComposerModeSwitchNormalizesDisplay(t *testing.T) {
	i18n.SetLanguage(i18n.LangEn)
	cases := []struct {
		name  string
		raw   string
		label string
		agent bool
	}{
		{name: "AGENT", raw: "AGENT", label: i18n.T("ai.mode.agent"), agent: true},
		{name: "empty", raw: "", label: i18n.T("ai.mode.ask"), agent: false},
		{name: "nope", raw: "nope", label: i18n.T("ai.mode.ask"), agent: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st, ctrl, _ := readyComposer(t)
			st.AgentMode = tc.raw
			win := renderComposer(t, st, ctrl, 420, 280, "agent-mode-norm.png")
			root := win.TestRender(nil)
			trigger := mustFindByLeaf(t, win, root, "agent-mode-trigger")
			if got := triggerText(t, trigger); got != tc.label {
				t.Fatalf("trigger label = %q, want %q (raw %q)", got, tc.label, tc.raw)
			}

			if err := win.TestClick(mustResolve(t, win, "agent-mode-trigger")); err != nil {
				t.Fatal(err)
			}
			root = win.TestRender(nil)
			agentBtn := mustFindByLeaf(t, win, root, "agent-mode-agent")
			askBtn := mustFindByLeaf(t, win, root, "agent-mode-ask")
			if agentBtn.Shape.A11YState.Has(gui.AccessStateSelected) != tc.agent {
				t.Fatalf("agent selected = %v, want %v (raw %q)",
					agentBtn.Shape.A11YState.Has(gui.AccessStateSelected), tc.agent, tc.raw)
			}
			if askBtn.Shape.A11YState.Has(gui.AccessStateSelected) == tc.agent {
				t.Fatalf("ask selected = %v, want %v (raw %q)",
					askBtn.Shape.A11YState.Has(gui.AccessStateSelected), !tc.agent, tc.raw)
			}
		})
	}
}

func TestComposerModeShortcutFocusGate(t *testing.T) {
	i18n.SetLanguage(i18n.LangEn)
	st, ctrl, _ := readyComposer(t)
	st.AgentOpen = true
	win := renderComposer(t, st, ctrl, 420, 280, "agent-mode-key.png")
	sc, ok := keybindui.ShortcutFor("CmdOrCtrl+Shift+M")
	if !ok {
		t.Fatal("shortcut parse failed")
	}
	if err := win.RegisterCommand(gui.Command{
		ID:       "keybind:ai.mode.toggle",
		Shortcut: sc,
		Global:   true,
		CanExecute: func(w *gui.Window) bool {
			return ctrl.AgentModeShortcutActive(w)
		},
		Execute: func(_ *gui.Event, w *gui.Window) {
			ctrl.AgentToggleMode(w)
		},
	}); err != nil {
		t.Fatal(err)
	}

	mods := gui.ModCtrl | gui.ModShift
	if runtime.GOOS == "darwin" {
		mods = gui.ModSuper | gui.ModShift
	}
	if err := win.TestKey(mustResolve(t, win, "agent-composer"), gui.KeyM, mods); err != nil {
		t.Fatal(err)
	}
	// Empty preference is Ask; the first toggle must land on Agent.
	if st.AgentMode != app.AgentModeAgent {
		t.Fatalf("composer shortcut mode = %q, want agent", st.AgentMode)
	}

	if err := win.TestKey(mustResolve(t, win, "focus-other"), gui.KeyM, mods); err != nil {
		t.Fatal(err)
	}
	if st.AgentMode != app.AgentModeAgent {
		t.Fatalf("shortcut outside the composer changed mode to %q", st.AgentMode)
	}

	st.AgentChat.Running = true
	if err := win.TestKey(mustResolve(t, win, "agent-composer"), gui.KeyM, mods); err != nil {
		t.Fatal(err)
	}
	if st.AgentMode != app.AgentModeAgent {
		t.Fatalf("shortcut while running changed mode to %q", st.AgentMode)
	}
}

func readyComposer(t *testing.T) (*app.State, *app.Controller, *config.Store) {
	t.Helper()
	store := &config.Store{Config: &config.Config{
		General: config.GeneralConfig{UserDataDir: t.TempDir()},
		AI: ai.Config{
			Enabled: true,
			Providers: []ai.ProviderConfig{
				{ID: "p1", Provider: ai.ProviderOpenAI, Model: "gpt-4o"},
			},
		},
	}}
	svc := agent.New(agent.Deps{Store: store, Logger: zap.NewNop()})
	ctrl := app.NewController(nil, nil, zap.NewNop())
	ctrl.SetAgent(svc)
	ctrl.SetBookmarkDial(app.BookmarkDialDeps{Store: store})
	chat := model.NewChat("s1")
	st := &app.State{AgentOpen: true, AgentChat: chat, AgentSessionID: "s1"}
	return st, ctrl, store
}

func renderComposer(t *testing.T, st *app.State, ctrl *app.Controller, width, height int, pngName string) *gui.Window {
	t.Helper()
	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  width,
		Height: height,
		State:  st,
		OnInit: func(w *gui.Window) {
			ctrl.SetWindow(w)
			w.SetView(func(w *gui.Window) gui.View {
				s := gui.State[app.State](w)
				body := gui.Column(gui.ContainerCfg{
					Sizing: gui.FillFit,
					Content: []gui.View{
						composer(w, ctrl, s, s.AgentChat),
						gui.Button(gui.ButtonCfg{
							ID:      "focus-other",
							Label:   "other",
							OnClick: func(gui.EventCtx) {},
						}),
					},
				})
				// Mirror Panel: stack the dismiss catcher above the
				// composer so outside clicks close the mode menu.
				layers := []gui.View{body}
				if s != nil && s.AgentModeMenuOpen {
					layers = append(layers, modeMenuDismissOverlay())
				}
				return gui.Stack(layout.Flush(gui.ContainerCfg{
					ID:      "agent-composer-test-stack",
					Sizing:  gui.FillFill,
					Content: layers,
				}))
			})
		},
	})
	png := filepath.Join(t.TempDir(), pngName)
	if err := soft.RenderToPNG(win, 2, png); err != nil {
		t.Fatal(err)
	}
	return win
}

func mustResolve(t *testing.T, win *gui.Window, leaf string) string {
	t.Helper()
	ids := win.ResolveID(leaf)
	if len(ids) == 0 {
		t.Fatalf("ResolveID(%q) empty", leaf)
	}
	return ids[0]
}

func centerX(ly *gui.Layout) float32 { return ly.Shape.X + ly.Shape.Width/2 }
func centerY(ly *gui.Layout) float32 { return ly.Shape.Y + ly.Shape.Height/2 }

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func widthName(w int) string {
	if w < 300 {
		return "narrow"
	}
	return "wide"
}

func triggerText(t *testing.T, ly *gui.Layout) string {
	t.Helper()
	if ly == nil || ly.Shape == nil {
		t.Fatal("nil trigger layout")
	}
	var walk func(*gui.Layout) string
	walk = func(n *gui.Layout) string {
		if n == nil || n.Shape == nil {
			return ""
		}
		if n.Shape.TC != nil && n.Shape.TC.Text != "" {
			return n.Shape.TC.Text
		}
		for i := range n.Children {
			if s := walk(&n.Children[i]); s != "" {
				return s
			}
		}
		return ""
	}
	if s := walk(ly); s != "" {
		return s
	}
	t.Fatal("trigger has no text")
	return ""
}
