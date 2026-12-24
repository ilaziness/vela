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
	case styleGNOME:
		return drawGNOME(w)
	case styleKDE:
		return drawKDE(w)
	case styleXFCE:
		return drawXFCE(w)
	case styleCinnamon:
		return drawCinnamon(w)
	case styleLinuxGeneric:
		return drawLinuxGeneric(w)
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

// captionCell describes one Interactive caption cell: full-strip height,
// custom hover fill, mouse OnClick and hover tip. Root ID is ID so
// Interactive hover state tracks the cell; the clickable face is ID+"-hit".
//
// HoverFace, when non-nil, replaces Face while hovered or armed (close
// turns white on the red fill). HoverDisc > 0 paints the hover/armed
// background as a centered disc of that diameter instead of filling the
// whole cell, so circular styles stay round regardless of titlebar height;
// Radius is only used when HoverDisc <= 0. The click target is always the
// full cell.
type captionCell struct {
	ID        string
	Label     string
	Width     float32
	Hover     gui.Color
	Armed     gui.Color
	Radius    gui.Radius
	HoverDisc float32
	Face      gui.View
	HoverFace gui.View
	OnClick   func(gui.EventCtx)
}

func captionHit(c captionCell) gui.View {
	return gui.Interactive(c.ID, func(is gui.InteractionState) gui.View {
		bg := gui.Color{}
		glyph := c.Face
		switch {
		case is.Armed && c.Armed != (gui.Color{}):
			bg = c.Armed
			if c.HoverFace != nil {
				glyph = c.HoverFace
			}
		case is.Hovered:
			bg = c.Hover
			if c.HoverFace != nil {
				glyph = c.HoverFace
			}
		}
		views := []gui.View{captionFace(c, bg, glyph)}
		if is.Hovered {
			views = append(views, tipBelow(c.ID+"-tip", c.Label))
		}
		return gui.Column(layout.Flush(gui.ContainerCfg{
			ID:      c.ID,
			Sizing:  gui.FitFill,
			Content: views,
		}))
	})
}

// captionFace draws the clickable cell. A positive HoverDisc layers a
// fixed circular background behind the glyph in a Stack; otherwise the
// cell itself takes the fill and radius.
func captionFace(c captionCell, bg gui.Color, glyph gui.View) gui.View {
	if c.HoverDisc <= 0 {
		return gui.Column(layout.Flush(gui.ContainerCfg{
			ID:      c.ID + "-hit",
			Sizing:  gui.FixedFill,
			Width:   c.Width,
			Color:   bg,
			Radius:  c.Radius,
			HAlign:  gui.HAlignCenter,
			VAlign:  gui.VAlignMiddle,
			OnClick: c.OnClick,
			A11YCfg: gui.A11YCfg{A11YLabel: c.Label},
			Content: []gui.View{glyph},
		}))
	}
	content := make([]gui.View, 0, 2)
	if bg != (gui.Color{}) {
		content = append(content, gui.Column(layout.Flush(gui.ContainerCfg{
			ID:     c.ID + "-hover",
			Sizing: gui.FixedFixed,
			Width:  c.HoverDisc,
			Height: c.HoverDisc,
			Color:  bg,
			Radius: gui.RadiusPx(c.HoverDisc / 2),
		})))
	}
	content = append(content, glyph)
	return gui.Stack(layout.Flush(gui.ContainerCfg{
		ID:      c.ID + "-hit",
		Sizing:  gui.FixedFill,
		Width:   c.Width,
		HAlign:  gui.HAlignCenter,
		VAlign:  gui.VAlignMiddle,
		OnClick: c.OnClick,
		A11YCfg: gui.A11YCfg{A11YLabel: c.Label},
		Content: content,
	}))
}
