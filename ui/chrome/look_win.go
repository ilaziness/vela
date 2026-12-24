package chrome

import (
	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/ui/icons"
	"github.com/ilaziness/vela/ui/layout"
)

// Win11-ish caption metrics and the canonical close hover red.
const (
	winControlWidth float32 = 46
	winCloseHover   int     = 0xE81123
	winCloseArmed   int     = 0xF1707A
	winIconSize     float32 = 10
)

func drawWindows(w *gui.Window) gui.View {
	th := gui.CurrentTheme()
	iconCfg := icons.CaptionIconCfg{Size: winIconSize, Color: th.TextStyleBody.Color}
	closeHoverCfg := iconCfg
	closeHoverCfg.Color = gui.RGB(255, 255, 255)

	maxIcon := icons.CaptionWinMaximizeIcon(iconCfg)
	if w.IsMaximized() {
		maxIcon = icons.CaptionWinRestoreIcon(iconCfg)
	}

	return gui.Row(layout.Flush(gui.ContainerCfg{
		ID:     "chrome-controls",
		Sizing: gui.FitFill,
		VAlign: gui.VAlignMiddle,
		Content: []gui.View{
			captionHit("chrome-min", minimizeLabel(), winControlWidth,
				th.ColorHover, gui.Color{}, gui.NoRadius,
				icons.CaptionWinMinimizeIcon(iconCfg), nil, onMinimize),
			captionHit("chrome-max", maximizeLabel(w), winControlWidth,
				th.ColorHover, gui.Color{}, gui.NoRadius,
				maxIcon, nil, onMaximize),
			captionHit("chrome-close", closeLabel(), winControlWidth,
				gui.Hex(winCloseHover), gui.Hex(winCloseArmed), gui.NoRadius,
				icons.CaptionWinCloseIcon(iconCfg),
				icons.CaptionWinCloseIcon(closeHoverCfg), onClose),
		},
	}))
}
