// accordion.go gives collapsible cards their accordion motion: ExpandPanel
// only flips its body between laid out and Invisible, so a toggle would snap
// the card to its new height. A height tween plus a clipping box eases the
// change. Chat bubble cards and the settings tool panels share it.

package layout

import (
	"time"

	"github.com/go-gui-org/go-gui/gui"
)

// accordionDuration is the accordion timing for one card.
const accordionDuration = 180 * time.Millisecond

// AccordionCard is one collapsible card: the open state it is heading for,
// the eased progress of its height tween, and the body height measured on
// the last frame. One value per card keeps the three in step.
type AccordionCard struct {
	Open     bool
	Progress float32
	Height   float32
}

// AccordionCfg configures one accordion card.
type AccordionCfg struct {
	// ID is the ExpandPanel ID; the body clip box uses ID+"-body".
	ID string
	// AnimID keys the height tween, one per card.
	AnimID string
	// Card nil means closed: a card never toggled has no state, so nothing
	// is measured.
	Card *AccordionCard
	Head gui.View
	// Body builds the body only while the card shows it; a collapsed card
	// never pays for it.
	Body func() gui.View
	// Padding is the outer frame of the panel; zero takes the theme default.
	Padding gui.Padding
	// BodyPadding is the inset inside the clip box, so it shrinks with the
	// content instead of snapping away.
	BodyPadding gui.Padding
	// Radius is the panel corner; zero takes the theme default.
	Radius gui.Radius
	// FocusDisabled opts the header out of the tab order, for cards that are
	// mouse targets only.
	FocusDisabled bool
	OnToggle      func(gui.EventCtx)
}

// Accordion renders an ExpandPanel whose body is clipped to the eased height
// while the card opens or closes, so content never paints outside the card.
func Accordion(w *gui.Window, cfg AccordionCfg) gui.View {
	open := cfg.Card != nil && (cfg.Card.Open || w.HasAnimation(cfg.AnimID))
	return gui.ExpandPanel(gui.ExpandPanelCfg{
		ID:             cfg.ID,
		Head:           cfg.Head,
		Open:           open,
		Sizing:         gui.FillFit,
		Padding:        cfg.Padding,
		PaddingContent: gui.PaddingNone,
		Radius:         cfg.Radius,
		FocusDisabled:  cfg.FocusDisabled,
		Content:        accordionBody(w, cfg, open),
		OnToggle:       cfg.OnToggle,
	})
}

// accordionBody returns the body for this frame: an empty placeholder while
// the card is closed, the inset body inside a clip box while it is open.
func accordionBody(w *gui.Window, cfg AccordionCfg, open bool) gui.View {
	if !open {
		return emptyAccordionBody()
	}
	card := cfg.Card
	var body gui.View
	if cfg.Body != nil {
		body = cfg.Body()
	}
	if body == nil {
		body = emptyAccordionBody()
	}
	padded := gui.Column(Flush(gui.ContainerCfg{
		Sizing:  gui.FillFit,
		Padding: cfg.BodyPadding,
		Content: []gui.View{body},
	}))
	bodyCfg := Flush(gui.ContainerCfg{
		ID:      cfg.ID + "-body",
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
	if w.HasAnimation(cfg.AnimID) {
		bodyCfg.Sizing = gui.FillFixed
		bodyCfg.Height = accordionBodyHeight(card.Height, card.Progress)
		bodyCfg.ClipContents = true
	}
	return gui.Column(bodyCfg)
}

// emptyAccordionBody is the placeholder a closed card hands to ExpandPanel,
// which always generates a body.
func emptyAccordionBody() gui.View {
	return gui.Column(Flush(gui.ContainerCfg{Sizing: gui.FillFit}))
}

// accordionBodyHeight is the clipped height for one tween frame. An unknown
// body (never laid out) keeps 1px: the body still arranges at its natural
// height there, so the first frame measures it and the card starts closed
// instead of flashing open.
func accordionBodyHeight(measured, progress float32) float32 {
	if measured <= 0 {
		return 1
	}
	if h := measured * progress; h > 1 {
		return h
	}
	return 1
}

// ToggleAccordion flips one card and eases its height toward the new state.
func ToggleAccordion(w *gui.Window, animID string, card *AccordionCard) {
	if card == nil {
		return
	}
	card.Open = !card.Open
	to := float32(1)
	if !card.Open {
		to = 0
	}
	w.AnimationAdd(&gui.TweenAnimation{
		AnimID:   animID,
		From:     card.Progress,
		To:       to,
		Duration: accordionDuration,
		Easing:   gui.EaseOutCubic,
		OnValue: func(v float32, _ *gui.Window) {
			card.Progress = v
		},
	})
}
