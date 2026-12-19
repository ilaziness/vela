package chrome

import (
	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/ui/layout"
)

func controlsFor(w *gui.Window, s style) gui.View {
	switch s {
	case styleDarwin:
		return drawDarwin(w)
	case styleLinux:
		return drawLinux(w)
	default:
		return drawWindows(w)
	}
}

// PlaceInRow inserts the current-style caption cluster into a row's
// content: leading styles prepend the cluster (+ gap); trailing styles
// append a FillFit spacer then the cluster. Callers never branch on GOOS.
func PlaceInRow(w *gui.Window, items []gui.View) []gui.View {
	return placeInRowFor(w, currentStyle(), items, true)
}

// PlaceInRowTight is PlaceInRow without the trailing Fill spacer. A row
// whose own first item is FillFit (the tab strip) fills the bar itself, so
// the spacer would split the leftover width with it and hand the tabs only
// half of the bar.
func PlaceInRowTight(w *gui.Window, items []gui.View) []gui.View {
	return placeInRowFor(w, currentStyle(), items, false)
}

func placeInRowFor(w *gui.Window, s style, items []gui.View, spacer bool) []gui.View {
	cluster := controlsFor(w, s)
	if s == styleDarwin {
		out := make([]gui.View, 0, len(items)+2)
		out = append(out, cluster, leadingGap())
		return append(out, items...)
	}
	out := make([]gui.View, 0, len(items)+2)
	out = append(out, items...)
	if spacer {
		out = append(out, gui.Rectangle(gui.RectangleCfg{Sizing: gui.FillFit}))
	}
	return append(out, cluster)
}

func leadingGap() gui.View {
	return gui.Rectangle(gui.RectangleCfg{
		Sizing: gui.FixedFixed,
		Width:  8,
		Height: 1,
	})
}

func onMinimize(ctx gui.EventCtx) {
	ctx.Window.Minimize()
	ctx.Consume()
}

func onMaximize(ctx gui.EventCtx) {
	if ctx.Window.IsMaximized() {
		ctx.Window.Restore()
	} else {
		ctx.Window.Maximize()
	}
	ctx.Consume()
}

func onClose(ctx gui.EventCtx) {
	gui.DispatchCloseRequest(ctx.Window)
	ctx.Consume()
}

func minimizeLabel() string { return i18n.T("window.minimize") }

func maximizeLabel(w *gui.Window) string {
	if w.IsMaximized() {
		return i18n.T("window.restore")
	}
	return i18n.T("window.maximize")
}

func closeLabel() string { return i18n.T("common.close") }

// tipBelow hangs the bubble under the control: these buttons live on
// the window's top edge, so the tip opens downward like a native
// caption tooltip.
func tipBelow(id, text string) gui.View {
	return layout.Tooltip(id, text, gui.FloatBottomCenter, gui.FloatTopCenter, -3, -3)
}

// captionHit is one Interactive caption cell: full-strip height, custom
// hover fill, mouse OnClick, hover tip. Root ID is id so Interactive
// hover state tracks the cell; the clickable face is id+"-hit".
// hoverFace, when non-nil, replaces face while hovered or armed (Win
// close turns white on the red fill).
func captionHit(id, label string, width float32, hover, armed gui.Color, radius gui.Radius, face, hoverFace gui.View, onClick func(gui.EventCtx)) gui.View {
	return gui.Interactive(id, func(is gui.InteractionState) gui.View {
		bg := gui.Color{}
		glyph := face
		switch {
		case is.Armed && armed != (gui.Color{}):
			bg = armed
			if hoverFace != nil {
				glyph = hoverFace
			}
		case is.Hovered:
			bg = hover
			if hoverFace != nil {
				glyph = hoverFace
			}
		}
		views := []gui.View{
			gui.Column(layout.Flush(gui.ContainerCfg{
				ID:      id + "-hit",
				Sizing:  gui.FixedFill,
				Width:   width,
				Color:   bg,
				Radius:  radius,
				HAlign:  gui.HAlignCenter,
				VAlign:  gui.VAlignMiddle,
				OnClick: onClick,
				A11YCfg: gui.A11YCfg{A11YLabel: label},
				Content: []gui.View{glyph},
			})),
		}
		if is.Hovered {
			views = append(views, tipBelow(id+"-tip", label))
		}
		return gui.Column(layout.Flush(gui.ContainerCfg{
			ID:      id,
			Sizing:  gui.FitFill,
			Content: views,
		}))
	})
}

func glyphText(s string, style gui.TextStyle) gui.View {
	return gui.Text(gui.TextCfg{Text: s, TextStyle: style})
}
