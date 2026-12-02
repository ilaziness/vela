package chrome

import (
	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/ui/layout"
)

// macOS traffic-light metrics and canonical colors.
// File is look_mac.go (not *_darwin.go) so all GOOS compile every look.
const (
	darwinLightSize    float32 = 12
	darwinHitWidth     float32 = 20 // 12px disc + 4px each side → 8px visual gap
	darwinClusterInset float32 = 12
	darwinClose                = 0xFF5F57
	darwinMin                  = 0xFEBC2E
	darwinMax                  = 0x28C840
)

func drawDarwin(w *gui.Window) gui.View {
	th := gui.CurrentTheme()
	glyphStyle := th.TextStyleIconXSmall
	glyphStyle.Color = gui.RGB(64, 64, 64)

	return gui.Interactive("chrome-controls", func(is gui.InteractionState) gui.View {
		showGlyphs := is.Hovered
		return gui.Row(layout.Flush(gui.ContainerCfg{
			ID:      "chrome-controls",
			Sizing:  gui.FitFill,
			VAlign:  gui.VAlignMiddle,
			Padding: gui.NewPadding(0, 0, 0, darwinClusterInset),
			Content: []gui.View{
				darwinLight("chrome-close", closeLabel(), gui.Hex(darwinClose),
					showGlyphs, "\u00D7", glyphStyle, onClose),
				darwinLight("chrome-min", minimizeLabel(), gui.Hex(darwinMin),
					showGlyphs, "\u2212", glyphStyle, onMinimize),
				darwinLight("chrome-max", maximizeLabel(w), gui.Hex(darwinMax),
					showGlyphs, "\u002B", glyphStyle, onMaximize),
			},
		}))
	})
}

func darwinLight(id, label string, fill gui.Color, showGlyph bool, glyph string, glyphStyle gui.TextStyle, onClick func(gui.EventCtx)) gui.View {
	disc := []gui.View{}
	if showGlyph {
		disc = append(disc, glyphText(glyph, glyphStyle))
	}
	return gui.Column(layout.Flush(gui.ContainerCfg{
		ID:      id,
		Sizing:  gui.FixedFill,
		Width:   darwinHitWidth,
		HAlign:  gui.HAlignCenter,
		VAlign:  gui.VAlignMiddle,
		OnClick: onClick,
		A11YCfg: gui.A11YCfg{A11YLabel: label},
		Content: []gui.View{
			gui.Column(layout.Flush(gui.ContainerCfg{
				ID:      id + "-disc",
				Sizing:  gui.FixedFixed,
				Width:   darwinLightSize,
				Height:  darwinLightSize,
				Radius:  gui.RadiusPx(darwinLightSize / 2),
				Color:   fill,
				HAlign:  gui.HAlignCenter,
				VAlign:  gui.VAlignMiddle,
				Content: disc,
			})),
		},
	}))
}
