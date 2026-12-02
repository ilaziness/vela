package chrome

import (
	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/ui/layout"
)

// GNOME-inspired trailing symbolic caption metrics.
// File is look_gnome.go (not *_linux.go) so all GOOS compile every look.
const linuxControlWidth float32 = 36

func drawLinux(w *gui.Window) gui.View {
	th := gui.CurrentTheme()
	icon := th.TextStyleIconSmall
	maxIcon := gui.IconExpand
	if w.IsMaximized() {
		maxIcon = gui.IconCompress
	}

	return gui.Row(layout.Flush(gui.ContainerCfg{
		ID:      "chrome-controls",
		Sizing:  gui.FitFill,
		VAlign:  gui.VAlignMiddle,
		Spacing: gui.SpacingTight,
		Content: []gui.View{
			captionHit("chrome-min", minimizeLabel(), linuxControlWidth,
				th.ColorHover, gui.Color{}, gui.RadiusSmall,
				glyphText(gui.IconMinus, icon), nil, onMinimize),
			captionHit("chrome-max", maximizeLabel(w), linuxControlWidth,
				th.ColorHover, gui.Color{}, gui.RadiusSmall,
				glyphText(maxIcon, icon), nil, onMaximize),
			captionHit("chrome-close", closeLabel(), linuxControlWidth,
				th.ColorErrorSubtle, gui.Color{}, gui.RadiusSmall,
				glyphText(gui.IconClose, icon), nil, onClose),
		},
	}))
}
