package chrome

import (
	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/ui/layout"
)

// Win11-ish caption metrics and the canonical close hover red.
const (
	winControlWidth float32 = 46
	winCloseHover           = 0xE81123
	winCloseArmed           = 0xF1707A
)

// Geometric caption glyphs (not Feather): short bar, square, restore
// pair, multiply. They read closer to Segoe MDL2 than icon-font strokes.
const (
	winGlyphMin     = "\u2013" // en dash
	winGlyphMax     = "\u25A1" // white square
	winGlyphRestore = "\u29C9" // two joined squares
	winGlyphClose   = "\u00D7" // multiplication sign
)

func drawWindows(w *gui.Window) gui.View {
	th := gui.CurrentTheme()
	icon := th.TextStyleBody
	icon.Size = th.TextStyleIconSmall.Size
	closeHoverFace := icon
	closeHoverFace.Color = gui.RGB(255, 255, 255)

	maxGlyph := winGlyphMax
	if w.IsMaximized() {
		maxGlyph = winGlyphRestore
	}

	return gui.Row(layout.Flush(gui.ContainerCfg{
		ID:     "chrome-controls",
		Sizing: gui.FitFill,
		VAlign: gui.VAlignMiddle,
		Content: []gui.View{
			captionHit("chrome-min", minimizeLabel(), winControlWidth,
				th.ColorHover, gui.Color{}, gui.NoRadius,
				glyphText(winGlyphMin, icon), nil, onMinimize),
			captionHit("chrome-max", maximizeLabel(w), winControlWidth,
				th.ColorHover, gui.Color{}, gui.NoRadius,
				glyphText(maxGlyph, icon), nil, onMaximize),
			captionHit("chrome-close", closeLabel(), winControlWidth,
				gui.Hex(winCloseHover), gui.Hex(winCloseArmed), gui.NoRadius,
				glyphText(winGlyphClose, icon),
				glyphText(winGlyphClose, closeHoverFace), onClose),
		},
	}))
}
