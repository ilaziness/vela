// expand.go gives the collapsible cards inside a message bubble their
// accordion motion: ExpandPanel only flips its body between laid out and
// Invisible, so a toggle would snap the card to its new height.

package agent

import (
	"time"

	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/ui/app"
	"github.com/ilaziness/vela/ui/layout"
)

// expandAnimDuration is the accordion timing for one bubble card.
const expandAnimDuration = 180 * time.Millisecond

// expandAnimID keys the height tween of one card. The key is the same one
// AgentCards uses ("reasoning-<msgID>-<idx>" / "tool-<callID>-out").
func expandAnimID(key string) string { return "agent-expand-" + key }

// cardState is the state of one bubble card, created on first use. Only
// the paths that write call it: a card never toggled has no entry.
func cardState(st *app.State, key string) *app.AgentCard {
	if st.AgentCards == nil {
		st.AgentCards = map[string]*app.AgentCard{}
	}
	c, ok := st.AgentCards[key]
	if !ok {
		c = &app.AgentCard{}
		st.AgentCards[key] = c
	}
	return c
}

// cardOpen reports whether a card paints its body this frame: it is open,
// or a collapse tween is still running. The tween is the only thing that
// keeps a closed card's body alive, so a card past its animation rests at
// what its state says — a stale progress cannot reopen it.
func cardOpen(w *gui.Window, st *app.State, key string) bool {
	c := st.AgentCards[key]
	return (c != nil && c.Open) || w.HasAnimation(expandAnimID(key))
}

// bubbleExpandPanel is the ExpandPanel of one bubble card. The body comes
// from expandBody, so both the reasoning card and the tool output card
// share the accordion, the compact padding and the mouse-only header.
func bubbleExpandPanel(w *gui.Window, st *app.State, key string, head, body gui.View) gui.View {
	body, open := expandBody(w, st, key, body)
	return gui.ExpandPanel(gui.ExpandPanelCfg{
		ID:      "agent-" + key,
		Head:    head,
		Open:    open,
		Sizing:  gui.FillFit,
		Padding: bubbleCardPadding(),
		// The body inset lives inside the clip box, so a collapse shrinks
		// it with the content instead of snapping it away.
		PaddingContent: gui.PaddingNone,
		// The header ring is a tab-order affordance; inside a bubble the
		// card is a mouse target and the accent ring reads as a stuck
		// selection after a click.
		FocusDisabled: true,
		Content:       body,
		OnToggle: func(ctx gui.EventCtx) {
			ctx.Consume()
			toggleExpand(ctx.Window, key)
		},
	})
}

// expandBody returns the body view for one ExpandPanel and whether the
// panel renders open. While the tween runs the body is clipped to the
// eased height, so its content never paints outside the shrinking card.
// A closed card still gets an empty body: ExpandPanel always generates one.
func expandBody(w *gui.Window, st *app.State, key string, body gui.View) (gui.View, bool) {
	if !cardOpen(w, st, key) {
		return emptyBody(), false
	}
	if body == nil {
		body = emptyBody()
	}
	card := cardState(st, key)
	padded := gui.Column(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FillFit,
		Padding: bodyInset(),
		Content: []gui.View{body},
	}))
	cfg := layout.Flush(gui.ContainerCfg{
		ID:      "agent-" + key + "-body",
		Sizing:  gui.FillFit,
		Content: []gui.View{padded},
		AmendLayout: func(ctx gui.EventCtx) {
			// The child keeps its natural height inside the clip, which is
			// the height the next collapse starts from.
			if ctx.Layout == nil || len(ctx.Layout.Children) == 0 {
				return
			}
			if h := ctx.Layout.Children[0].Shape.Height; h > 0 {
				card.Height = h
			}
		},
	})
	if w.HasAnimation(expandAnimID(key)) {
		cfg.Sizing = gui.FillFixed
		cfg.Height = expandBodyHeight(card.Height, card.Progress)
		cfg.ClipContents = true
	}
	return gui.Column(cfg), true
}

// bodyInset is the gap between the panel body and its content. It sits
// inside the clip box instead of ExpandPanel's PaddingContent, so a
// collapse shrinks the gap along with the content.
func bodyInset() gui.Padding { return gui.NewPadding(0, 7, 7, 7) }

// emptyBody is the placeholder a closed card hands to ExpandPanel, which
// always generates a body.
func emptyBody() gui.View {
	return gui.Column(layout.Flush(gui.ContainerCfg{Sizing: gui.FillFit}))
}

// expandBodyHeight is the clipped height for one tween frame. An unknown
// body (never laid out) keeps 1px: the body still arranges at its natural
// height there, so the first frame measures it and the card starts closed
// instead of flashing open.
func expandBodyHeight(measured, progress float32) float32 {
	if measured <= 0 {
		return 1
	}
	if h := measured * progress; h > 1 {
		return h
	}
	return 1
}

// toggleExpand flips one card and eases its height toward the new state.
func toggleExpand(w *gui.Window, key string) {
	st := gui.State[app.State](w)
	card := cardState(st, key)
	card.Open = !card.Open
	to := float32(1)
	if !card.Open {
		to = 0
	}
	w.AnimationAdd(&gui.TweenAnimation{
		AnimID:   expandAnimID(key),
		From:     card.Progress,
		To:       to,
		Duration: expandAnimDuration,
		Easing:   gui.EaseOutCubic,
		OnValue: func(v float32, win *gui.Window) {
			cardState(gui.State[app.State](win), key).Progress = v
		},
	})
}
