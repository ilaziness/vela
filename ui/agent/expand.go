// expand.go gives the collapsible cards inside a message bubble their
// accordion motion through the shared layout.Accordion helper.

package agent

import (
	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/ui/app"
	"github.com/ilaziness/vela/ui/layout"
)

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
// from the caller only while the card shows it, so both the reasoning card
// and the tool output card share the accordion, the compact padding and the
// mouse-only header.
func bubbleExpandPanel(w *gui.Window, st *app.State, key string, head, body gui.View) gui.View {
	return layout.Accordion(w, layout.AccordionCfg{
		ID:            "agent-" + key,
		AnimID:        expandAnimID(key),
		Card:          st.AgentCards[key],
		Head:          head,
		Body:          func() gui.View { return body },
		Padding:       bubbleCardPadding(),
		BodyPadding:   bodyInset(),
		FocusDisabled: true,
		OnToggle: func(ctx gui.EventCtx) {
			ctx.Consume()
			toggleExpand(ctx.Window, key)
		},
	})
}

// bodyInset is the gap between the panel body and its content. It sits
// inside the clip box instead of ExpandPanel's PaddingContent, so a
// collapse shrinks the gap along with the content.
func bodyInset() gui.Padding { return gui.NewPadding(0, 7, 7, 7) }

// toggleExpand flips one card and eases its height toward the new state.
func toggleExpand(w *gui.Window, key string) {
	st := gui.State[app.State](w)
	layout.ToggleAccordion(w, expandAnimID(key), cardState(st, key))
}
