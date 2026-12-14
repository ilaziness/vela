package agent

import (
	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/internal/ai"
	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/ui/app"
	"github.com/ilaziness/vela/ui/layout"
)

// modeSwitch is the Ask/Agent trigger on the composer action row, after
// attach and before send. Clicks do not take focus (FocusDisabled).
// Width follows the label + compact padding (FitFit); the actions-row
// spacer absorbs leftover space so the send button stays on the right.
// The dropdown lists Ask and Agent.
//
// Display and selection follow ai.NormalizeMode: only normalized agent
// shows as Agent; empty, ask, and unknown all show as Ask.
//
// This view only reads AgentModeMenuOpen. Closing the menu while a run
// starts belongs at the BeginRun call sites in ui/app, not here.
// Outside-click dismiss is a FillFill overlay (modeMenuDismissOverlay)
// stacked by the panel / test host above the session content.
func modeSwitch(ctrl *app.Controller, st *app.State, disabled bool) gui.View {
	raw := ""
	if st != nil {
		raw = st.AgentMode
	}
	mode := ai.NormalizeMode(raw)
	label := i18n.T("ai.mode.ask")
	if mode == app.AgentModeAgent {
		label = i18n.T("ai.mode.agent")
	}
	// FitFit keeps the trigger content-sized; clip only the trigger
	// label if a tight row still constrains it. The float menu must
	// stay outside ClipContents or it is cut off.
	trigger := gui.Row(layout.Flush(gui.ContainerCfg{
		Sizing:       gui.FitFit,
		MinWidth:     32,
		Clip:         true,
		ClipContents: true,
		VAlign:       gui.VAlignMiddle,
		Content: []gui.View{
			gui.Button(gui.ButtonCfg{
				ID:            "agent-mode-trigger",
				Label:         label,
				Variant:       gui.ButtonGhost,
				Sizing:        gui.FitFit,
				MinWidth:      32,
				Padding:       gui.NewPadding(4, 4, 4, 4),
				FocusDisabled: true,
				Disabled:      disabled,
				HAlign:        gui.Some(gui.HAlignCenter),
				VAlign:        gui.Some(gui.VAlignMiddle),
				OnClick: func(ctx gui.EventCtx) {
					ctx.Consume()
					s := gui.State[app.State](ctx.Window)
					if s == nil || disabled {
						return
					}
					s.AgentModeMenuOpen = !s.AgentModeMenuOpen
				},
			}),
		},
	}))
	content := []gui.View{trigger}
	if st != nil && st.AgentModeMenuOpen && !disabled {
		content = append(content, modeMenu(ctrl, mode))
	}
	return gui.Row(layout.Flush(gui.ContainerCfg{
		ID:       "agent-mode-switch",
		Sizing:   gui.FitFit,
		MinWidth: 34, // trigger floor 32 + leading pad 2
		VAlign:   gui.VAlignMiddle,
		// 2px keeps a hairline gap after the compact attach button.
		Padding: gui.NewPadding(0, 0, 0, 2),
		Content: content,
	}))
}

func modeMenu(ctrl *app.Controller, current string) gui.View {
	th := gui.CurrentTheme()
	return gui.Column(layout.Flush(gui.ContainerCfg{
		ID:            "agent-mode-menu",
		Sizing:        gui.FitFit,
		Color:         th.ColorPanel,
		ColorBorder:   th.ColorBorder,
		SizeBorder:    gui.BorderPx(1),
		Radius:        gui.RadiusSmall,
		Padding:       gui.NewPadding(4, 4, 4, 4),
		Spacing:       gui.SpacingTight,
		Float:         true,
		FloatAutoFlip: true,
		FloatAnchor:   gui.FloatBottomLeft,
		FloatTieOff:   gui.FloatTopLeft,
		FloatZIndex:   20,
		Content: []gui.View{
			modeMenuItem(ctrl, "agent-mode-ask", i18n.T("ai.mode.ask"), app.AgentModeAsk, current == app.AgentModeAsk),
			modeMenuItem(ctrl, "agent-mode-agent", i18n.T("ai.mode.agent"), app.AgentModeAgent, current == app.AgentModeAgent),
		},
	}))
}

func modeMenuItem(ctrl *app.Controller, id, label, mode string, selected bool) gui.View {
	variant := gui.ButtonGhost
	var a11y gui.AccessState
	if selected {
		variant = gui.ButtonPrimary
		a11y = gui.AccessStateSelected
	}
	return gui.Button(gui.ButtonCfg{
		ID:            id,
		Label:         label,
		Variant:       variant,
		Sizing:        gui.FillFit,
		Padding:       gui.NewPadding(4, 4, 4, 4),
		FocusDisabled: true,
		A11YState:     a11y,
		HAlign:        gui.Some(gui.HAlignStart),
		VAlign:        gui.Some(gui.VAlignMiddle),
		OnClick: func(ctx gui.EventCtx) {
			ctx.Consume()
			s := gui.State[app.State](ctx.Window)
			if s != nil {
				s.AgentModeMenuOpen = false
			}
			ctrl.AgentSetMode(ctx.Window, mode)
		},
	})
}

// modeMenuDismissOverlay is a full-size transparent click catcher for
// outside-click dismiss. Hosts stack it above session content while the
// menu is open; the float menu (Z=20) stays above this layer so items
// remain clickable. A press here closes the menu and does not change
// AgentMode.
func modeMenuDismissOverlay() gui.View {
	return gui.Column(layout.Flush(gui.ContainerCfg{
		ID:     "agent-mode-menu-dismiss",
		Sizing: gui.FillFill,
		Color:  gui.ColorTransparent,
		OnClick: func(ctx gui.EventCtx) {
			ctx.Consume()
			closeAgentModeMenu(ctx.Window)
		},
	}))
}

func closeAgentModeMenu(w *gui.Window) {
	if w == nil {
		return
	}
	if s := gui.State[app.State](w); s != nil {
		s.AgentModeMenuOpen = false
	}
}
