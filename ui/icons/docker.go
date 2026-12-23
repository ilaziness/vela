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

// DockerIcon paints the embedded Simple Icons Docker logo SVG (v16.41.0).
// Feather has no Docker glyph; Color recolors the monochrome fill to match
// the theme.
func DockerIcon(cfg DockerIconCfg) gui.View {
	return svgIcon(dockerSVG, cfg.Size, cfg.Color)
}
