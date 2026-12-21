package layout

import (
	"time"

	"github.com/go-gui-org/go-gui/gui"
)

// FadeDuration is the app-wide fade in/out duration. Panel and tab
// content transitions (SFTP surface, settings content / AI tabs) all
// tween over this one value so the motion feels alike everywhere.
const FadeDuration = 320 * time.Millisecond

// FadeEasing shapes every fade tween. A cubic in-out spreads the change
// across the whole duration, so the fade reads as long as it is; easing
// out front-loads most of the opacity into the first half and feels
// quicker than the duration says.
func FadeEasing(t float32) float32 { return gui.EaseInOutCubic(t) }

// fadeIn restarts animID as a 0→1 opacity tween that writes into alpha.
// Areas go through FadeOnChange instead of calling this directly; a fade
// still running is replaced rather than stacked.
func fadeIn(w *gui.Window, animID string, alpha *float32) {
	w.AnimationRemove(animID)
	*alpha = 0
	w.AnimationAdd(&gui.TweenAnimation{
		AnimID:   animID,
		From:     0,
		To:       1,
		Duration: FadeDuration,
		Easing:   FadeEasing,
		OnValue:  func(v float32, _ *gui.Window) { *alpha = v },
	})
}

// FadeAlpha is the opacity a fade-managed area paints at: the tween value
// while its animation runs, full otherwise. It is the read-side
// counterpart of FadeOnChange, so a fade area needs no seeded resting
// value and a hand-built state (tests) still paints opaque.
func FadeAlpha(w *gui.Window, animID string, alpha float32) float32 {
	if w.HasAnimation(animID) {
		return alpha
	}
	return 1
}

// FadeOnChange restarts animID when key differs from what the area last
// painted, so a region fades in whenever what it displays changes —
// first mount included. Call it at the top of the view build, then paint
// through Fade(FadeAlpha(...)).
func FadeOnChange(w *gui.Window, animID, key string, seen *string, alpha *float32) {
	if *seen == key {
		return
	}
	*seen = key
	fadeIn(w, animID, alpha)
}

// FadeUnder is FadeOnChange for an area inside another fading area.
// FadeUnder is FadeOnChange for an area inside another fading area.
// Nested fades multiply their opacities, so a body fades only when no
// outer fade is running; while one is, it paints opaque and just records
// the key, so the outer fade settles over a uniform region and the next
// content change still fades once the outer animation is done.
//
// The outer area must trigger before the inner one is built in the same
// view build (the shell-style "trigger, build, paint" order); otherwise
// the inner fade starts on the frame the outer one is about to, and the
// two stack. Hand-built states and tests without an outer fade fall
// through to a normal FadeOnChange.
func FadeUnder(w *gui.Window, outerAnimID, animID, key string, seen *string, alpha *float32) {
	if !w.HasAnimation(outerAnimID) {
		FadeOnChange(w, animID, key, seen, alpha)
		return
	}
	w.AnimationRemove(animID)
	*seen = key
}

// Fade wraps content painted at alpha. Sizing must match the wrapped
// content's own sizing; at rest (alpha 1) the wrapper is dropped so the
// settled tree keeps its original shape.
//
// go-gui opacity is per shape, not inherited by children, so the alpha
// is pushed down the generated subtree from AmendLayout — setting it on
// the wrapper alone paints nothing.
func Fade(alpha float32, sizing gui.Sizing, content gui.View) gui.View {
	if alpha >= 0.999 {
		return content
	}
	return gui.Column(Flush(gui.ContainerCfg{
		Sizing:      sizing,
		Content:     []gui.View{content},
		AmendLayout: FadeAmend(alpha),
	}))
}

// FadeAmend is the AmendLayout of a view painted at alpha: use it on a
// container whose own size must be kept (a fixed-width column), where
// Fade's wrapper would change the layout.
func FadeAmend(alpha float32) func(gui.EventCtx) {
	if alpha >= 0.999 {
		return nil
	}
	return func(ctx gui.EventCtx) { FadeSubtree(ctx.Layout, alpha) }
}

// FadeSubtree multiplies the opacity of layout and everything below it.
// Fades are read once per frame, so the walk is cheap and leaves no
// state behind: the next generation rebuilds at full opacity.
func FadeSubtree(layout *gui.Layout, alpha float32) {
	if layout == nil || layout.Shape == nil || alpha >= 0.999 {
		return
	}
	layout.Shape.Opacity *= alpha
	for i := range layout.Children {
		FadeSubtree(&layout.Children[i], alpha)
	}
}
