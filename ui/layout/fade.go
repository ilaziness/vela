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

// FadeIn restarts animID as a 0→1 opacity tween that writes into alpha.
// Content mounted on the same click therefore fades in instead of
// popping; a fade still running is replaced rather than stacked.
func FadeIn(w *gui.Window, animID string, alpha *float32) {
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
// counterpart of FadeIn, so a fade area needs no seeded resting value and
// a hand-built state (tests) still paints opaque.
func FadeAlpha(w *gui.Window, animID string, alpha float32) float32 {
	if w.HasAnimation(animID) {
		return alpha
	}
	return 1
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
		Sizing:  sizing,
		Content: []gui.View{content},
		AmendLayout: func(ctx gui.EventCtx) {
			FadeSubtree(ctx.Layout, alpha)
		},
	}))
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
