// Two sibling boxes: a top toolbar pane and a body pane.
// Not the official frameless card (one outer box with the header inside).
//
//	cd example/caption-bar && go run .
package main

import (
	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend"
)

func main() {
	gui.SetTheme(gui.ThemeDark)
	w := gui.NewWindow(gui.WindowCfg{
		Title:       "caption-bar",
		Width:       520,
		Height:      280,
		Decorations: gui.DecorationNone,
		OnInit:      func(w *gui.Window) { w.SetView(mainView) },
	})
	backend.Run(w)
}

func mainView(w *gui.Window) gui.View {
	th := gui.CurrentTheme()
	return gui.Column(gui.ContainerCfg{
		Sizing:     gui.FillFill,
		Padding:    gui.PaddingNone,
		Radius:     gui.NoRadius,
		SizeBorder: gui.NoBorder,
		Spacing:    gui.NoSpacing,
		Content: []gui.View{
			toolbar(w, th),
			body(th),
		},
	})
}

func toolbar(w *gui.Window, th gui.Theme) gui.View {
	max := "Max"
	if w.IsMaximized() {
		max = "Restore"
	}
	return gui.Row(gui.ContainerCfg{
		Sizing:     gui.FillFixed,
		Height:     40,
		Padding:    gui.NewPadding(0, th.SpacingMedium, 0, th.SpacingMedium),
		Radius:     gui.NoRadius,
		SizeBorder: gui.NoBorder,
		Spacing:    gui.SpacingSmall,
		VAlign:     gui.VAlignMiddle,
		Color:      th.ColorPanel,
		OnMouseDown: func(ctx gui.EventCtx) {
			ctx.Window.StartWindowDrag()
			ctx.Consume()
		},
		Content: []gui.View{
			gui.Text(gui.TextCfg{
				Text:      "Titlebar gypq",
				TextStyle: th.TextStyleDisplay,
			}),
			gui.Row(gui.ContainerCfg{Sizing: gui.FillFit, SizeBorder: gui.NoBorder}),
			winBtn("min", "Min", func(ctx gui.EventCtx) {
				ctx.Window.Minimize()
				ctx.Consume()
			}),
			winBtn("max", max, func(ctx gui.EventCtx) {
				if ctx.Window.IsMaximized() {
					ctx.Window.Restore()
				} else {
					ctx.Window.Maximize()
				}
				ctx.Consume()
			}),
			winBtn("close", "Close", func(ctx gui.EventCtx) {
				ctx.Window.Close()
				ctx.Consume()
			}),
		},
	})
}

func body(th gui.Theme) gui.View {
	return gui.Column(gui.ContainerCfg{
		Sizing:     gui.FillFill,
		Padding:    gui.PaddingNone,
		Radius:     gui.NoRadius,
		SizeBorder: gui.NoBorder,
		HAlign:     gui.HAlignCenter,
		VAlign:     gui.VAlignMiddle,
		Color:      th.ColorBackground,
		Content: []gui.View{
			gui.Label("Hello", th.TextStyleDisplay),
		},
	})
}

func winBtn(id, label string, onClick func(gui.EventCtx)) gui.View {
	return gui.Button(gui.ButtonCfg{
		ID:      id,
		A11YCfg: gui.A11YCfg{A11YLabel: label},
		Content: []gui.View{gui.Text(gui.TextCfg{Text: label})},
		OnClick: onClick,
	})
}
