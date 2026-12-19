// Package agent renders the AI assistant side panel: bind status, session
// picker, streaming transcript (markdown / reasoning / tool cards /
// approvals) and the composer.
package agent

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/highlight"

	"github.com/ilaziness/vela/internal/ai"
	"github.com/ilaziness/vela/internal/ai/tool"
	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/ui/agent/model"
	"github.com/ilaziness/vela/ui/app"
	"github.com/ilaziness/vela/ui/icons"
	"github.com/ilaziness/vela/ui/layout"
)

// Panel is the right-edge assistant column.
func Panel(w *gui.Window, ctrl *app.Controller) gui.View {
	st := gui.State[app.State](w)
	th := gui.CurrentTheme()
	chat := st.AgentChat

	content := []gui.View{header(w, ctrl, st)}
	// The Stack wrapper is unconditional: it contributes a segment to
	// the transcript's effective ID, and the scroll offset is keyed by
	// that ID. Wrapping only while the jump button is visible would move
	// the offset to a fresh key, so the transcript would flip between
	// two scroll positions on every frame.
	transcriptLayers := []gui.View{transcript(w, ctrl, st, chat)}
	if v := jumpToBottom(w); v != nil {
		transcriptLayers = append(transcriptLayers, v)
	}
	transcriptView := gui.Stack(layout.Flush(gui.ContainerCfg{
		ID:      "agent-transcript-stack",
		Sizing:  gui.FillFill,
		Content: transcriptLayers,
	}))
	body := []gui.View{transcriptView}
	if dock := planDock(w, st, chat); dock != nil {
		body = append(body, dock)
	}
	body = append(body, composer(w, ctrl, st, chat))
	content = append(content, gui.Column(layout.Flush(gui.ContainerCfg{
		ID:      "agent-body",
		Sizing:  gui.FillFill,
		Content: body,
	})))

	main := gui.Column(layout.Flush(gui.ContainerCfg{
		ID:      "agent-panel",
		Sizing:  gui.FillFill,
		Color:   th.ColorPanel,
		Content: content,
	}))
	layers := []gui.View{main}
	if st.AgentHistoryOpen {
		layers = append(layers, historyOverlay(w, ctrl, st))
	}
	// Outside-click dismiss for the mode menu: a FillFill catcher above
	// the session content. The float menu sits in its own Z layer (20),
	// so items stay clickable; the trigger is under this overlay, so a
	// press there closes without toggling mode.
	if st.AgentModeMenuOpen {
		layers = append(layers, modeMenuDismissOverlay())
	}
	// Unconditional for the same reason as the transcript's Stack: the
	// history overlay adds a layer, and an ID-bearing ancestor appearing
	// mid-run would re-key every scroll offset below it.
	return gui.Stack(layout.Flush(gui.ContainerCfg{
		ID:      "agent-panel-stack",
		Sizing:  gui.FillFill,
		Content: layers,
	}))
}

// transcriptScrollID resolves the transcript's effective scroll ID: its
// ancestors carry IDs, so the leaf alone does not address the scrollable.
// ok is false until a frame carrying the transcript has been laid out.
func transcriptScrollID(w *gui.Window) (string, bool) {
	if ids := w.ResolveID("agent-transcript"); len(ids) > 0 {
		return ids[0], true
	}
	return "", false
}

// jumpToBottom is the floating scroll-to-bottom button shown while the
// transcript is scrolled away from the end. It is a Float rather than a
// full-size Stack layer, so it only takes the pointer over the button
// itself and leaves the transcript's hover and wheel handling intact.
func jumpToBottom(w *gui.Window) gui.View {
	sid, ok := transcriptScrollID(w)
	if !ok {
		return nil
	}
	pct := w.ScrollVerticalPct(sid)
	if pct <= 0.02 || pct >= 0.92 {
		return nil
	}
	th := gui.CurrentTheme()
	return gui.Column(layout.Flush(gui.ContainerCfg{
		ID:           "agent-jump-bottom",
		Sizing:       gui.FitFit,
		Float:        true,
		FloatAnchor:  gui.FloatBottomRight,
		FloatTieOff:  gui.FloatBottomRight,
		FloatOffsetX: -12,
		FloatOffsetY: -12,
		FloatZIndex:  10,
		Content: []gui.View{
			gui.Button(gui.ButtonCfg{
				ID:            "agent-jump-bottom-btn",
				Variant:       gui.ButtonSecondary,
				FocusDisabled: true,
				Radius:        gui.RadiusLarge,
				Content: []gui.View{
					gui.Text(gui.TextCfg{Text: gui.IconArrowDown, TextStyle: th.TextStyleIconSmall}),
				},
				OnClick: func(ctx gui.EventCtx) {
					ctx.Consume()
					if sid, ok := transcriptScrollID(ctx.Window); ok {
						ctx.Window.ScrollVerticalToPct(sid, 1)
					}
				},
			}),
		},
	}))
}

// planToolName is the tool that carries the authoring plan snapshot. It is
// rendered by planDock and kept out of the transcript bubbles.
const planToolName = tool.UpsertPlan

// planTask mirrors the upsert_plan payload (internal/ai/tool.PlanSnapshot).
type planTask struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
}
type planSnapshot struct {
	Title string     `json:"title"`
	Tasks []planTask `json:"tasks"`
}

// latestPlan returns the most recent upsert_plan payload in the transcript.
func latestPlan(chat *model.Chat) *planSnapshot {
	if chat == nil {
		return nil
	}
	var snap *planSnapshot
	for _, m := range chat.Messages {
		for _, b := range m.Blocks {
			if b.Kind != model.BlockTool || b.Tool == nil || b.Tool.Name != planToolName || len(b.Tool.Input) == 0 {
				continue
			}
			var ps planSnapshot
			if json.Unmarshal(b.Tool.Input, &ps) == nil && len(ps.Tasks) > 0 {
				cp := ps
				snap = &cp
			}
		}
	}
	return snap
}

// planDock is the collapsible plan panel above the composer. Collapsed it
// shows only the plan title; expanded it lists tasks with live statuses.
func planDock(w *gui.Window, st *app.State, chat *model.Chat) gui.View {
	plan := latestPlan(chat)
	if plan == nil {
		return nil
	}
	th := gui.CurrentTheme()
	key := "agent-plan"
	if st.AgentExpanded == nil {
		st.AgentExpanded = map[string]bool{}
	}
	open := st.AgentExpanded[key]

	title := plan.Title
	if title == "" {
		title = i18n.T("ai.plan.title")
	}
	head := gui.Row(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FillFit,
		VAlign:  gui.VAlignMiddle,
		Spacing: gui.SpacingTight,
		Content: []gui.View{
			gui.Text(gui.TextCfg{Text: gui.IconListBullet, TextStyle: th.TextStyleIconSmall, Sizing: gui.FitFit}),
			gui.Text(gui.TextCfg{
				Text:      layout.Ellipsize(title, 200, func(s string) float32 { return w.TextWidth(s, th.TextStyleLabel) }),
				TextStyle: th.TextStyleLabel,
				Sizing:    gui.FillFit,
			}),
		},
	}))

	var tasks []gui.View
	if open {
		for _, t := range plan.Tasks {
			tasks = append(tasks, planTaskRow(th, t))
		}
	}
	return gui.Column(layout.Flush(gui.ContainerCfg{
		ID:      "agent-plan-dock",
		Sizing:  gui.FillFit,
		Padding: gui.NewPadding(2, 6, 2, 6),
		Color:   th.ColorInterior,
		Content: []gui.View{
			gui.ExpandPanel(gui.ExpandPanelCfg{
				ID:   "agent-plan-expand",
				Head: head,
				Open: open,
				// ExpandPanel's theme default is PadAll(PadMedium) (14),
				// which stacks on the dock's own padding and leaves the
				// collapsed row looking like an empty box.
				Padding: gui.NewPadding(4, 4, 4, 4),
				Sizing:  gui.FillFit,
				Content: gui.Column(layout.Flush(gui.ContainerCfg{Sizing: gui.FillFit, Spacing: gui.SpacingTight, Content: tasks})),
				OnToggle: func(ctx gui.EventCtx) {
					ctx.Consume()
					s := gui.State[app.State](ctx.Window)
					if s.AgentExpanded == nil {
						s.AgentExpanded = map[string]bool{}
					}
					s.AgentExpanded[key] = !open
				},
			}),
		},
	}))
}

func planTaskRow(th gui.Theme, t planTask) gui.View {
	glyph := gui.IconClock
	style := th.TextStyleSecondary
	label := i18n.T("ai.plan.pending")
	switch t.Status {
	case "running":
		glyph = gui.IconClock
		style = th.TextStyleLabel
		label = i18n.T("ai.plan.running")
	case "done":
		glyph = gui.IconCheck
		style = th.TextStyleSecondary
		label = i18n.T("ai.plan.done")
	case "failed":
		glyph = gui.IconClose
		style = th.TextStyleError
		label = i18n.T("ai.plan.failed")
	}
	return gui.Row(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FillFit,
		VAlign:  gui.VAlignTop,
		Spacing: gui.SpacingTight,
		Content: []gui.View{
			gui.Text(gui.TextCfg{Text: glyph, TextStyle: th.TextStyleIconXSmall, Sizing: gui.FitFit}),
			gui.Text(gui.TextCfg{Text: t.Title, TextStyle: th.TextStyleBodySmall, Mode: gui.TextModeWrap, Sizing: gui.FillFit}),
			gui.Text(gui.TextCfg{Text: label, TextStyle: style, Sizing: gui.FitFit}),
		},
	}))
}

// transcript is the scrollable message list.
func transcript(w *gui.Window, ctrl *app.Controller, st *app.State, chat *model.Chat) gui.View {
	th := gui.CurrentTheme()
	sid, laidOut := transcriptScrollID(w)
	switch {
	case chat != nil && st.AgentScrollChat != chat:
		// A transcript shown for the first time (panel opened or session
		// switched) starts at the end. The scroll ID only resolves after
		// a laid-out frame, and every pull reads the height laid out on
		// the previous frame — right after a load that is still the old
		// content. So the first pull is never taken as final: the next
		// frame says whether it landed, and a longer chat needs another.
		if laidOut {
			if st.AgentScrollPushed && w.ScrollVerticalPct(sid) > 0.99 {
				st.AgentScrollChat = chat
				st.AgentScrollPushed = false
				st.AgentSeenRev = chat.Rev
			} else {
				w.ScrollVerticalToPct(sid, 1)
				st.AgentScrollPushed = true
			}
		}
	case chat != nil && chat.Rev != st.AgentSeenRev:
		st.AgentSeenRev = chat.Rev
		if laidOut && (chat.Running || w.ScrollVerticalPct(sid) > 0.7) {
			w.ScrollVerticalToPct(sid, 1)
		}
	}

	var msgs []gui.View
	switch {
	case chat == nil:
		msgs = append(msgs, hint(th, i18n.T("common.loading")))
	case len(chat.Messages) == 0:
		msgs = append(msgs, hint(th, i18n.T("ai.chat.empty")))
	default:
		for _, m := range chat.Messages {
			if v := messageView(w, ctrl, st, chat, m); v != nil {
				msgs = append(msgs, v)
			}
		}
		// Approvals whose tool block is gone (edge cases) still surface
		// inline at the end of the transcript.
		for _, ap := range chat.Approvals {
			if !approvalInTranscript(chat, ap) {
				msgs = append(msgs, approvalCard(w, ctrl, ap))
			}
		}
	}

	return gui.Column(layout.Flush(gui.ContainerCfg{
		ID:         "agent-transcript",
		Sizing:     gui.FillFill,
		Scrollable: true,
		ScrollMode: gui.ScrollVerticalOnly,
		// Vertical viewport: a sideways bar could only track the gutters,
		// and it parks over the last message.
		ScrollbarCfgX: &gui.ScrollbarCfg{Overflow: gui.ScrollbarHidden},
		Clip:          true,
		Spacing:       gui.SpacingMedium,
		// Right pad is the gutter the overlaid scrollbar draws in.
		// ClipContents must stay off: its stencil bracket masks the
		// scrollbar too, hiding it. Clip alone scissors the content.
		Padding: gui.NewPadding(8, 12, 8, 8),
		Content: msgs,
	}))
}

func hint(th gui.Theme, text string) gui.View {
	return gui.Text(gui.TextCfg{
		Text:      text,
		TextStyle: th.TextStyleSecondary,
		Mode:      gui.TextModeWrap,
		Sizing:    gui.FillFit,
	})
}

// messageView renders one chat turn in messenger style: avatar + name +
// bubble + meta row. User turns sit on the right (avatar outermost),
// assistant turns on the left.
func messageView(w *gui.Window, ctrl *app.Controller, st *app.State, chat *model.Chat, m *model.Message) gui.View {
	th := gui.CurrentTheme()
	isUser := m.Role == model.RoleUser

	var blocks []gui.View
	if isUser {
		// The bubble spans the row, so the text itself carries the right
		// alignment: go-gui only distributes Fill children, so a wrapping
		// box cannot shrink back to its content.
		style := th.TextStyleBody
		style.Align = gui.TextAlignRight
		blocks = append(blocks, gui.Text(gui.TextCfg{
			ID:        "agent-msg-text-" + m.ID,
			Text:      m.Text(),
			TextStyle: style,
			Mode:      gui.TextModeWrap,
			Sizing:    gui.FillFit,
			// Selectable content: drag to select, Ctrl+C to copy. FocusSkip
			// keeps it out of the tab order.
			Focusable: true,
			FocusSkip: true,
		}))
		if row := messageAttachRow(ctrl, m); row != nil {
			blocks = append(blocks, row)
		}
	} else {
		for i, b := range m.Blocks {
			if v := blockView(w, ctrl, st, chat, m, b, i); v != nil {
				blocks = append(blocks, v)
			}
		}
		if m.Status == model.MsgCancelled {
			blocks = append(blocks, gui.Text(gui.TextCfg{
				Text:      i18n.T("ai.chat.stopped"),
				TextStyle: th.TextStyleSecondary,
				Sizing:    gui.FillFit,
			}))
		}
		if m.Status == model.MsgRunning {
			blocks = append(blocks, orbRow(m))
		}
	}

	if !isUser && len(blocks) == 0 {
		// A turn whose only block is hidden (an upsert_plan call) has nothing
		// to show here; the plan dock already carries it.
		return nil
	}

	bubbleColor := th.ColorInterior
	avatarBg := th.ColorActive
	avatarIcon := icons.RobotIcon(icons.RobotIconCfg{
		Size:  th.TextStyleIconSmall.Size,
		Color: th.TextStyleIconSmall.Color,
	})
	name := i18n.T("ai.chat.user_assistant")
	if isUser {
		bubbleColor = th.ColorAccentSubtle
		avatarBg = th.ColorSelect
		avatarIcon = gui.Text(gui.TextCfg{Text: gui.IconUser, TextStyle: th.TextStyleIconSmall})
		name = i18n.T("ai.chat.user_you")
	}

	align := gui.HAlignLeft
	if isUser {
		align = gui.HAlignRight
	}
	aligned := func(v gui.View) gui.View {
		return gui.Row(layout.Flush(gui.ContainerCfg{
			Sizing:  gui.FillFit,
			HAlign:  align,
			Content: []gui.View{v},
		}))
	}

	bubble := gui.Column(layout.Flush(gui.ContainerCfg{
		ID:      "agent-bubble-" + m.ID,
		Sizing:  gui.FillFit,
		Color:   bubbleColor,
		Radius:  gui.RadiusMedium,
		Padding: gui.NewPadding(8, 10, 4, 10),
		Spacing: gui.SpacingTight,
		Content: blocks,
	}))

	// Caption actions: theme button inset is 12px left/right, too wide
	// under a bubble. Keep a small hit area without looking like a pill.
	metaBtnPad := gui.PadVH(2, 4)
	metaBtn := func(id, label string, disabled bool, onClick func(gui.EventCtx)) gui.View {
		return gui.Button(gui.ButtonCfg{
			ID:            id,
			Variant:       gui.ButtonGhost,
			FocusDisabled: true,
			Disabled:      disabled,
			Padding:       metaBtnPad,
			Content: []gui.View{
				gui.Text(gui.TextCfg{Text: label, TextStyle: th.TextStyleCaptionSmall}),
			},
			OnClick: onClick,
		})
	}
	copyBtn := metaBtn("agent-copy-"+m.ID, i18n.T("ai.chat.copy"), false, func(ctx gui.EventCtx) {
		ctx.Consume()
		ctx.Window.SetClipboard(m.Text())
	})
	timeLabel := gui.Text(gui.TextCfg{
		ID:        "agent-time-" + m.ID,
		Text:      msgTime(m.Time),
		TextStyle: th.TextStyleCaptionSmall,
		Sizing:    gui.FitFit,
	})

	var metaItems []gui.View
	if isUser {
		// User: [resend] [copy] [time], packed to the right.
		metaItems = []gui.View{
			metaBtn("agent-resend-"+m.ID, i18n.T("ai.chat.resend"),
				!ctrl.AgentServiceReady() || (chat != nil && chat.Running),
				func(ctx gui.EventCtx) {
					ctx.Consume()
					atts := append([]model.Attachment(nil), m.Attachments...)
					ctrl.AgentSend(m.Text(), atts)
				}),
			copyBtn,
			timeLabel,
		}
	} else {
		// Assistant keeps the original meta: time on the left, copy on its right.
		metaItems = []gui.View{timeLabel, copyBtn}
	}
	meta := gui.Row(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FillFit,
		HAlign:  align,
		VAlign:  gui.VAlignMiddle,
		Spacing: gui.SpacingTight,
		Content: metaItems,
	}))

	body := gui.Column(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FillFit,
		Spacing: gui.SpacingTight,
		Content: []gui.View{
			aligned(gui.Text(gui.TextCfg{
				Text:      name,
				TextStyle: th.TextStyleCaption,
				Sizing:    gui.FitFit,
			})),
			bubble,
			meta,
		},
	}))

	avatar := gui.Column(layout.Flush(gui.ContainerCfg{
		Sizing: gui.FixedFixed,
		Width:  30,
		Height: 30,
		Color:  avatarBg,
		Radius: gui.RadiusLarge,
		HAlign: gui.HAlignCenter,
		VAlign: gui.VAlignMiddle,
		Content: []gui.View{
			avatarIcon,
		},
	}))

	rowContent := []gui.View{avatar, body}
	if isUser {
		rowContent = []gui.View{body, avatar}
	}
	return gui.Row(layout.Flush(gui.ContainerCfg{
		ID:     "agent-msg-" + m.ID,
		Sizing: gui.FillFit,
		VAlign: gui.VAlignTop,
		// The avatar belongs to the message, not beside it: a sibling gap
		// left the bubble and its name line floating away from it.
		Spacing: gui.SpacingSmall,
		Content: rowContent,
	}))
}

// orbRow is the streaming indicator at the bottom of a running assistant
// bubble: a solving orb while reasoning streams, a breathing orb while
// waiting for the model otherwise. Both labels are fixed English so the
// indicator reads the same in every UI language.
//
// Composed here instead of ThinkingOrbLabel because that widget exposes no
// size override: its orb is always the 20 pt preset, where the breathing
// ring's dots fall below a pixel and the shape reads as a flat smear. The
// box is pinned square (ThinkingOrb scales X and Y independently, so a
// stretched box would squash the ring) and scaled up by a constant factor,
// which thickens the marks without changing the aspect.
func orbRow(m *model.Message) gui.View {
	design := gui.ThinkingOrbBreathing
	text := "Working"
	if n := len(m.Blocks); n > 0 && m.Blocks[n-1].Kind == model.BlockReasoning {
		design = gui.ThinkingOrbSolving
		text = "Thinking"
	}
	side := float32(gui.ThinkingOrbSmall.Length()) * 1.25
	return gui.Row(layout.Flush(gui.ContainerCfg{
		ID:      "agent-orb-" + m.ID,
		Sizing:  gui.FillFit,
		VAlign:  gui.VAlignMiddle,
		Spacing: gui.SpacingSmall,
		Content: []gui.View{
			gui.ThinkingOrb(gui.ThinkingOrbCfg{
				ID:     "agent-orb-icon-" + m.ID,
				Design: design,
				Size:   gui.ThinkingOrbSmall,
				Sizing: gui.FixedFixed,
				Width:  side,
				Height: side,
			}),
			gui.Text(gui.TextCfg{
				ID:        "agent-orb-text-" + m.ID,
				Text:      text,
				TextStyle: gui.CurrentTheme().TextStyleSecondary,
				Sizing:    gui.FitFit,
				Anim:      gui.TextAnimCfg{Kind: gui.TextAnimShimmer, Repeat: true},
			}),
		},
	}))
}

// msgTime formats a unix timestamp: HH:MM today, else short date+time.
func msgTime(ts int64) string {
	if ts <= 0 {
		return ""
	}
	t := time.Unix(ts, 0)
	now := time.Now()
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		return t.Format("15:04")
	}
	return t.Format("2006-01-02 15:04")
}

// bubbleCardPadding is the inset of the collapsible cards inside a
// message bubble. ExpandPanel's default is PadAll(14), which stacks on the
// bubble's padding and leaves a one-line head sitting in an empty box.
func bubbleCardPadding() gui.Padding { return gui.PadVH(3, 6) }

// blockView renders one ordered piece of an assistant message.
func blockView(w *gui.Window, ctrl *app.Controller, st *app.State, chat *model.Chat, m *model.Message, b *model.Block, idx int) gui.View {
	th := gui.CurrentTheme()
	switch b.Kind {
	case model.BlockReasoning:
		key := fmt.Sprintf("reasoning-%s-%d", m.ID, idx)
		label := i18n.T("ai.chat.thinking")
		if idx < len(m.Blocks)-1 || m.Status != model.MsgRunning {
			label = i18n.T("ai.chat.thought")
		}
		head := gui.Row(layout.Flush(gui.ContainerCfg{
			Sizing:  gui.FillFit,
			VAlign:  gui.VAlignMiddle,
			Spacing: gui.SpacingTight,
			Content: []gui.View{
				gui.Text(gui.TextCfg{
					Text:      label,
					TextStyle: th.TextStyleSecondary,
					Sizing:    gui.FillFit,
				}),
			},
		}))
		return bubbleExpandPanel(w, st, key, head, gui.Text(gui.TextCfg{
			Text:      b.Text,
			TextStyle: th.TextStyleSecondary,
			Mode:      gui.TextModeWrap,
			Sizing:    gui.FillFit,
		}))
	case model.BlockTool:
		if b.Tool != nil && b.Tool.Name == planToolName && b.Tool.Status != model.ToolAwaiting {
			// The plan dock above the composer already renders this tool's
			// snapshot; repeating the raw call and its JSON in the bubble
			// interrupts the conversation. An approval (unlikely for this
			// tool) still falls through so its buttons stay reachable.
			return nil
		}
		if b.Tool != nil && b.Tool.Status == model.ToolAwaiting {
			if ap := findApproval(chat, b.Tool.ID); ap != nil {
				return approvalCard(w, ctrl, ap)
			}
		}
		return toolCard(w, st, b.Tool)
	default:
		if strings.TrimSpace(b.Text) == "" {
			return nil
		}
		style := gui.DefaultMarkdownStyle()
		style.CodeHighlighter = highlight.Default()
		return w.Markdown(gui.MarkdownCfg{
			ID:                  "agent-md-" + m.ID + "-" + fmt.Sprint(idx),
			Source:              b.Text,
			Style:               style,
			DisableExternalAPIs: true,
			AllowRemoteImages:   false,
			AllowLocalImages:    false,
			// Focusable is what enables cross-block selection; the widget
			// keeps itself out of the tab order.
			Focusable: true,
		})
	}
}

// toolCard renders one tool invocation: name, status, args, output.
func toolCard(w *gui.Window, st *app.State, t *model.ToolCall) gui.View {
	th := gui.CurrentTheme()
	if t == nil {
		return nil
	}

	statusText, statusStyle := toolStatusText(th, t.Status)
	header := gui.Row(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FillFit,
		VAlign:  gui.VAlignMiddle,
		Spacing: gui.SpacingTight,
		Content: []gui.View{
			gui.Text(gui.TextCfg{Text: gui.IconCode, TextStyle: th.TextStyleIconSmall, Sizing: gui.FitFit}),
			gui.Text(gui.TextCfg{ID: "agent-tool-name-" + t.ID, Text: toolLabel(t.Name), TextStyle: th.TextStyleBody, Sizing: gui.FitFit}),
			gui.Text(gui.TextCfg{Text: statusText, TextStyle: statusStyle, Sizing: gui.FillFit}),
		},
	}))

	content := []gui.View{header}
	if summary := toolInputSummary(t); summary != "" {
		content = append(content, codeBlock(th, "agent-tool-in-"+t.ID, summary))
	}
	if t.ErrorText != "" {
		content = append(content, gui.Text(gui.TextCfg{
			ID:        "agent-tool-err-" + t.ID,
			Text:      t.ErrorText,
			TextStyle: th.TextStyleError,
			Mode:      gui.TextModeWrap,
			Sizing:    gui.FillFit,
			Focusable: true,
			FocusSkip: true,
		}))
	}
	if out := rawText(t.Output); out != "" {
		key := "tool-" + t.ID + "-out"
		outHead := gui.Row(layout.Flush(gui.ContainerCfg{
			Sizing:  gui.FillFit,
			VAlign:  gui.VAlignMiddle,
			Spacing: gui.SpacingTight,
			Content: []gui.View{
				gui.Text(gui.TextCfg{Text: i18n.T("ai.chat.tool_output"), TextStyle: th.TextStyleSecondary, Sizing: gui.FillFit}),
			},
		}))
		// The code block is built only while the card shows it: the tree is
		// built every frame either way, and tokenizing the output is this
		// card's expensive part.
		var outBody gui.View
		if cardOpen(w, st, key) {
			outBody = shellOutput("agent-tool-out-"+t.ID, out)
		}
		content = append(content, bubbleExpandPanel(w, st, key, outHead, outBody))
	}

	return gui.Column(layout.Flush(gui.ContainerCfg{
		ID:      "agent-tool-" + t.ID,
		Sizing:  gui.FillFit,
		Spacing: gui.SpacingTight,
		Padding: gui.PadVH(4, 6),
		Color:   th.ColorBackground,
		Radius:  gui.RadiusSmall,
		Content: content,
	}))
}

// codeBlock renders one plain code line. It is content, so it is
// selectable (drag / Ctrl+C) but skipped by tab traversal.
func codeBlock(th gui.Theme, id, text string) gui.View {
	return gui.Text(gui.TextCfg{
		ID:        id,
		Text:      text,
		TextStyle: th.TextStyleCodeSmall,
		Mode:      gui.TextModeWrap,
		Sizing:    gui.FillFit,
		Focusable: true,
		FocusSkip: true,
	})
}

func toolStatusText(th gui.Theme, s model.ToolStatus) (string, gui.TextStyle) {
	switch s {
	case model.ToolAwaiting:
		return i18n.T("ai.chat.state.awaiting_approval"), th.TextStyleSecondary
	case model.ToolSuccess:
		return i18n.T("ai.chat.state.done"), th.TextStyleSecondary
	case model.ToolError:
		return i18n.T("ai.chat.state.failed"), th.TextStyleError
	case model.ToolDenied:
		return i18n.T("ai.chat.state.denied"), th.TextStyleSecondary
	default:
		return i18n.T("ai.chat.state.running"), th.TextStyleSecondary
	}
}

// toolLabelKeys maps builtin tool names to their localized display names.
var toolLabelKeys = map[string]string{
	tool.UpsertPlan:         "ai.chat.tool.upsert_plan",
	tool.RunSSHCommand:      "ai.chat.tool.run_ssh_command",
	tool.ReadLocalFile:      "ai.chat.tool.read_local_file",
	tool.WriteLocalFile:     "ai.chat.tool.write_local_file",
	tool.ListLocalDirectory: "ai.chat.tool.list_local_directory",
	tool.WebSearch:          "ai.chat.tool.web_search",
	tool.ReadTerminal:       "ai.chat.tool.read_terminal",
	tool.UseSkill:           "ai.chat.tool.use_skill",
}

// toolLabel renders a tool name for humans: builtins use localized names,
// unknown tools (e.g. MCP "<server>_<tool>") fall back to a readable form.
func toolLabel(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return i18n.T("ai.chat.tool.generic")
	}
	if key, ok := toolLabelKeys[name]; ok {
		// A missing translation returns the key itself; fall through to the
		// readable form instead of showing "ai.chat.tool.<name>" in the card.
		if label := i18n.T(key); label != key {
			return label
		}
	}
	return humanizeToolName(name)
}

// humanizeToolName turns snake_case into sentence case, e.g.
// "github_search_repositories" -> "Github search repositories".
func humanizeToolName(name string) string {
	r := []rune(strings.ReplaceAll(name, "_", " "))
	if len(r) > 0 {
		r[0] = unicode.ToUpper(r[0])
	}
	return string(r)
}

// toolInputSummary renders tool args compactly; run_ssh_command shows the
// command first for readability.
func toolInputSummary(t *model.ToolCall) string {
	if len(t.Input) == 0 {
		return ""
	}
	var m map[string]any
	if err := json.Unmarshal(t.Input, &m); err == nil {
		if cmd, ok := m["command"].(string); ok && cmd != "" {
			if t.Name == tool.RunSSHCommand {
				return "$ " + cmd
			}
		}
	}
	return rawText(t.Input)
}

func rawText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return string(raw)
	}
	if s, ok := v.(string); ok {
		return s
	}
	var sb strings.Builder
	enc := json.NewEncoder(&sb)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
	return strings.TrimRight(sb.String(), "\n")
}

// findApproval returns the pending approval bound to a tool call id.
func findApproval(chat *model.Chat, callID string) *model.Approval {
	if chat == nil {
		return nil
	}
	for _, ap := range chat.Approvals {
		if ap.ToolCallID == callID {
			return ap
		}
	}
	return nil
}

// approvalInTranscript reports whether the approval's tool block is still
// present and awaiting inside the transcript.
func approvalInTranscript(chat *model.Chat, ap *model.Approval) bool {
	for _, m := range chat.Messages {
		for _, b := range m.Blocks {
			if b.Kind == model.BlockTool && b.Tool != nil &&
				b.Tool.ID == ap.ToolCallID && b.Tool.Status == model.ToolAwaiting {
				return true
			}
		}
	}
	return false
}

// approvalCard is the approve/deny card rendered inline in the transcript.
func approvalCard(w *gui.Window, ctrl *app.Controller, ap *model.Approval) gui.View {
	th := gui.CurrentTheme()
	return gui.Column(layout.Flush(gui.ContainerCfg{
		ID:      "agent-approval-" + ap.ID,
		Sizing:  gui.FillFit,
		Spacing: gui.SpacingTight,
		Padding: gui.NewPadding(6, 8, 6, 8),
		Color:   th.ColorActive,
		Radius:  gui.RadiusSmall,
		Content: []gui.View{
			gui.Row(layout.Flush(gui.ContainerCfg{
				Sizing:  gui.FillFit,
				VAlign:  gui.VAlignMiddle,
				Spacing: gui.SpacingTight,
				Content: []gui.View{
					gui.Text(gui.TextCfg{Text: gui.IconShield, TextStyle: th.TextStyleIconSmall, Sizing: gui.FitFit}),
					gui.Text(gui.TextCfg{
						Text:      fmt.Sprintf("%s: %s", i18n.T("ai.chat.state.awaiting_approval"), toolLabel(ap.ToolName)),
						TextStyle: th.TextStyleLabel,
						Sizing:    gui.FillFit,
					}),
				},
			})),
			codeBlock(th, "agent-approval-in-"+ap.ID, rawText(ap.Input)),
			gui.Row(layout.Flush(gui.ContainerCfg{
				Sizing:  gui.FillFit,
				Spacing: gui.SpacingSmall,
				Content: approvalButtons(w, ctrl, ap),
			})),
		},
	}))
}

// approvalButtons renders approve / run-in-terminal / deny for one pending
// approval. The terminal button only applies to run_ssh_command and only
// when the assistant-bound tab has a live terminal pane to type into.
// In Ask mode, Agent-only tools (write / plan / non-read-only MCP) are
// shown read-only: no approve or run-in-terminal; Deny remains so the
// hold can be cleared without switching modes.
func approvalButtons(w *gui.Window, ctrl *app.Controller, ap *model.Approval) []gui.View {
	st := gui.State[app.State](w)
	askLocked := st != nil && ai.IsAskMode(st.AgentMode) && !ctrl.AgentAskAllowsTool(ap.ToolName)
	if askLocked {
		return []gui.View{
			gui.Text(gui.TextCfg{
				Text:      i18n.T("ai.mode.approval_ask_readonly"),
				TextStyle: gui.CurrentTheme().TextStyleLabel,
				Sizing:    gui.FillFit,
			}),
			gui.Button(gui.ButtonCfg{
				ID:      "agent-deny-" + ap.ID,
				Label:   i18n.T("ai.chat.deny"),
				Variant: gui.ButtonGhost,
				OnClick: func(ctx gui.EventCtx) {
					ctx.Consume()
					ctrl.AgentRespondApproval(ap.ID, false, "")
				},
			}),
		}
	}
	btns := []gui.View{
		gui.Button(gui.ButtonCfg{
			ID:      "agent-approve-" + ap.ID,
			Label:   i18n.T("ai.chat.approve"),
			Variant: gui.ButtonPrimary,
			OnClick: func(ctx gui.EventCtx) {
				ctx.Consume()
				ctrl.AgentRespondApproval(ap.ID, true, "")
			},
		}),
	}
	if ap.ToolName == tool.RunSSHCommand && ctrl.AgentTerminalAvailable(st) {
		btns = append(btns, gui.Button(gui.ButtonCfg{
			ID:      "agent-runterm-" + ap.ID,
			Label:   i18n.T("ai.chat.run_in_terminal"),
			Variant: gui.ButtonSecondary,
			OnClick: func(ctx gui.EventCtx) {
				ctx.Consume()
				ctrl.AgentRunCommandInTerminal(ap.ID)
			},
		}))
	}
	btns = append(btns, gui.Button(gui.ButtonCfg{
		ID:      "agent-deny-" + ap.ID,
		Label:   i18n.T("ai.chat.deny"),
		Variant: gui.ButtonGhost,
		OnClick: func(ctx gui.EventCtx) {
			ctx.Consume()
			ctrl.AgentRespondApproval(ap.ID, false, "")
		},
	}))
	return btns
}

// composer is the bottom input row: multiline draft + send/stop.
func composer(w *gui.Window, ctrl *app.Controller, st *app.State, chat *model.Chat) gui.View {
	th := gui.CurrentTheme()
	running := chat != nil && chat.Running
	svcReady := ctrl.AgentServiceReady()

	placeholder := i18n.T("ai.chat.placeholder")
	if !svcReady {
		placeholder = i18n.T("ai.chat.disabled_hint")
	}
	input := gui.Input(gui.InputCfg{
		ID:          "agent-composer",
		Mode:        gui.InputMultiline,
		Scrollable:  true,
		Text:        st.AgentDraft,
		Placeholder: placeholder,
		Sizing:      gui.FillFit,
		// The frame owns the outline and the fill: a border here would read
		// as a second, nested box.
		SizeBorder: gui.NoBorder,
		Colors:     gui.Flat(gui.ColorTransparent),
		Padding:    gui.NewPadding(2, 4, 2, 4),
		// A Fit-height Input takes its height from the text, so a stated
		// Height is added on top of the content instead of floor-ing it.
		// Min/Max bound the growth: the field stays one line tall when
		// empty, grows with the draft, and scrolls once it hits the cap.
		MinHeight: 44,
		MaxHeight: 160,
		Disabled:  !svcReady,
		OnTextChanged: func(text string, ctx gui.EventCtx) {
			gui.State[app.State](ctx.Window).AgentDraft = text
			ctrl.NoteActivity()
		},
	})

	modelOpts := ctrl.AgentProviderOptions()
	hasModels := len(modelOpts) > 0
	action := gui.Button(gui.ButtonCfg{
		ID:            "agent-send",
		Variant:       gui.ButtonPrimary,
		FocusDisabled: true,
		Disabled:      !svcReady || (!running && (!hasModels || strings.TrimSpace(st.AgentDraft) == "")),
		Content: []gui.View{
			gui.Text(gui.TextCfg{
				Text:      map[bool]string{true: gui.IconStop, false: gui.IconPaperPlane}[running],
				TextStyle: th.TextStyleIconSmall,
			}),
		},
		OnClick: func(ctx gui.EventCtx) {
			ctx.Consume()
			closeAgentModeMenu(ctx.Window)
			s := gui.State[app.State](ctx.Window)
			if running {
				ctrl.AgentStop()
				return
			}
			text := strings.TrimSpace(s.AgentDraft)
			if text == "" {
				return
			}
			atts := append([]model.Attachment(nil), s.AgentAttachments...)
			s.AgentDraft = ""
			s.AgentAttachments = nil
			ctrl.AgentSend(text, atts)
		},
	})

	// Theme ghost inset is ~12px L/R — too wide for a lone paperclip.
	attachBtn := layout.IconTipButton(layout.IconTipButtonCfg{
		ID: "agent-attach",
		IconView: icons.PaperclipIcon(icons.PaperclipIconCfg{
			Size:  th.TextStyleIconSmall.Size,
			Color: th.TextStyleIconSmall.Color,
		}),
		Tip:      i18n.T("ai.attach.add"),
		Th:       th,
		Variant:  gui.ButtonGhost,
		Padding:  gui.PadVH(4, 4),
		Disabled: !svcReady || running,
		OnClick: func(ctx gui.EventCtx) {
			ctx.Consume()
			closeAgentModeMenu(ctx.Window)
			ctrl.AgentPickAttachments(ctx.Window)
		},
	})

	var selectedModel []string
	if st.AgentSelectedProviderID != "" {
		selectedModel = []string{st.AgentSelectedProviderID}
	} else if len(modelOpts) > 0 {
		selectedModel = []string{modelOpts[0].Value}
	}
	modelSelect := gui.Select(gui.SelectCfg{
		ID:            "agent-model-select",
		Options:       modelOpts,
		Selected:      selectedModel,
		Placeholder:   i18n.T("settings.ai.select_model"),
		Sizing:        gui.FillFit,
		MinWidth:      40,
		MaxWidth:      160,
		NoWrap:        true,
		FloatZIndex:   20,
		Padding:       gui.PadVH(4, 6),
		FocusDisabled: true,
		Disabled:      !svcReady || running || !hasModels,
		A11YCfg:       gui.A11YCfg{A11YLabel: i18n.T("settings.ai.select_model")},
		OnSelect: func(vals []string, ctx gui.EventCtx) {
			ctx.Consume()
			closeAgentModeMenu(ctx.Window)
			if len(vals) > 0 {
				ctrl.AgentSetProvider(ctx.Window, vals[0])
			}
		},
	})

	// Tight clip: the theme's focus glow paints outside the field and would
	// read as a second outline inside the frame.
	fieldClip := gui.Column(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FillFit,
		Clip:    true,
		Content: []gui.View{input},
	}))

	body := []gui.View{}
	if row := draftAttachRow(ctrl, st.AgentAttachments); row != nil {
		body = append(body, row)
	}
	body = append(body,
		fieldClip,
		gui.Row(layout.Flush(gui.ContainerCfg{
			ID:      "agent-composer-actions",
			Sizing:  gui.FillFit,
			Spacing: gui.SpacingTight,
			VAlign:  gui.VAlignMiddle,
			Content: []gui.View{
				attachBtn,
				modeSwitch(ctrl, st, !svcReady || running),
				gui.Row(layout.Flush(gui.ContainerCfg{Sizing: gui.FillFit})),
				modelSelect,
				action,
			},
		})),
	)
	box := gui.Column(layout.Flush(gui.ContainerCfg{
		ID:          "agent-composer-box",
		Sizing:      gui.FillFit,
		Spacing:     gui.SpacingTight,
		Padding:     gui.NewPadding(8, 6, 6, 6),
		Color:       th.ColorBackground,
		ColorBorder: th.ColorBorder,
		SizeBorder:  gui.BorderThin,
		Radius:      gui.RadiusLarge,
		// Focus is applied after arrange and can move without a rebuild, so
		// the frame recolors itself every frame.
		AmendLayout: func(ctx gui.EventCtx) {
			if ctx.Layout == nil || ctx.Window == nil {
				return
			}
			border := th.ColorBorder
			if app.FocusInAgentComposer(ctx.Window) {
				border = th.ColorBorderFocus
			}
			ctx.Layout.Shape.ColorBorder = border
		},
		// The frame reads as one field, so a press on its own padding puts
		// the caret in the draft instead of clearing focus.
		OnClick: func(ctx gui.EventCtx) {
			ctx.Consume()
			if !svcReady {
				return
			}
			if ids := ctx.Window.ResolveID("agent-composer"); len(ids) > 0 {
				ctx.Window.SetFocus(ids[0])
			}
		},
		Content: body,
	}))
	return gui.Column(layout.Flush(gui.ContainerCfg{
		ID:      "agent-composer-row",
		Sizing:  gui.FillFit,
		Spacing: gui.SpacingTight,
		Padding: gui.NewPadding(4, 6, 6, 6),
		Content: []gui.View{box},
	}))
}
