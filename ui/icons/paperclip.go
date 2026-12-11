package icons

import (
	_ "embed"

	"github.com/go-gui-org/go-gui/gui"
)

//go:embed paperclip.svg
var paperclipSVG string

// PaperclipIconCfg configures the paperclip glyph.
type PaperclipIconCfg struct {
	Size  float32
	Color gui.Color
}

// PaperclipIcon paints the embedded Feather paperclip SVG. The bundled
// face has no paperclip; Color recolors stroke="currentColor".
func PaperclipIcon(cfg PaperclipIconCfg) gui.View {
	return svgIcon(paperclipSVG, cfg.Size, cfg.Color)
}
