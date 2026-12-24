package chrome

import (
	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/ui/icons"
	"github.com/ilaziness/vela/ui/layout"
)

// Cinnamon Mint-Y trailing caption: 16px symbolic glyphs in 32px hit
// cells with a 26px circular hover disc; close hovers on Mint-Y's red
// with a white glyph.
const (
	cinnamonControlWidth float32 = 32
	cinnamonIconSize     float32 = 16
	cinnamonHoverDisc    float32 = 26
	cinnamonCloseHover   int     = 0xE62D42
	cinnamonCloseArmed   int     = 0xC8263A
)

func drawCinnamon(w *gui.Window) gui.View {
	th := gui.CurrentTheme()
	iconCfg := icons.CaptionIconCfg{Size: cinnamonIconSize, Color: th.TextStyleIconSmall.Color}
	closeHoverCfg := iconCfg
	closeHoverCfg.Color = gui.RGB(255, 255, 255)

	maxIcon := icons.CaptionCinnamonMaximizeIcon(iconCfg)
	if w.IsMaximized() {
		maxIcon = icons.CaptionCinnamonRestoreIcon(iconCfg)
	}

	return gui.Row(layout.Flush(gui.ContainerCfg{
		ID:      "chrome-controls",
		Sizing:  gui.FitFill,
		VAlign:  gui.VAlignMiddle,
		Spacing: gui.SpacingTight,
		Content: []gui.View{
			captionHit(captionCell{
				ID: "chrome-min", Label: minimizeLabel(), Width: cinnamonControlWidth,
				Hover: th.ColorHover, HoverDisc: cinnamonHoverDisc,
				Face: icons.CaptionCinnamonMinimizeIcon(iconCfg), OnClick: onMinimize,
			}),
			captionHit(captionCell{
				ID: "chrome-max", Label: maximizeLabel(w), Width: cinnamonControlWidth,
				Hover: th.ColorHover, HoverDisc: cinnamonHoverDisc,
				Face: maxIcon, OnClick: onMaximize,
			}),
			captionHit(captionCell{
				ID: "chrome-close", Label: closeLabel(), Width: cinnamonControlWidth,
				Hover: gui.Hex(cinnamonCloseHover), Armed: gui.Hex(cinnamonCloseArmed),
				HoverDisc: cinnamonHoverDisc,
				Face:      icons.CaptionCinnamonCloseIcon(iconCfg),
				HoverFace: icons.CaptionCinnamonCloseIcon(closeHoverCfg),
				OnClick:   onClose,
			}),
		},
	}))
}
