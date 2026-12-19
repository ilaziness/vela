package layout

import "github.com/go-gui-org/go-gui/gui"

// DismissCatcher is the transparent full-size layer a floating menu mounts
// under itself: it consumes the press that lands outside the menu and runs
// onDismiss. Menus keep their own float layer (a higher Z) above the
// catcher, so their items stay clickable.
func DismissCatcher(id string, onDismiss func(ctx gui.EventCtx)) gui.View {
	return gui.Column(Flush(gui.ContainerCfg{
		ID:     id,
		Sizing: gui.FillFill,
		Color:  gui.ColorTransparent,
		OnClick: func(ctx gui.EventCtx) {
			ctx.Consume()
			onDismiss(ctx)
		},
	}))
}
