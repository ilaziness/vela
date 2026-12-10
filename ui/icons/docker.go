package icons

import (
	_ "embed"

	"github.com/go-gui-org/go-gui/gui"
)

//go:embed docker.svg
var dockerSVG string

// DockerIconCfg configures the Docker whale glyph.
type DockerIconCfg struct {
	Size  float32
	Color gui.Color
}

// DockerIcon paints the embedded Docker logo SVG. Feather has no Docker
// glyph; Color recolors the monochrome fill to match the theme.
func DockerIcon(cfg DockerIconCfg) gui.View {
	size := cfg.Size
	if size <= 0 {
		size = 16
	}
	return gui.Svg(gui.SvgCfg{
		SvgData:   dockerSVG,
		Width:     size,
		Height:    size,
		Color:     cfg.Color,
		NoAnimate: true,
		Sizing:    gui.FixedFixed,
	})
}
