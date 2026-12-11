package icons

import "github.com/go-gui-org/go-gui/gui"

// svgIcon paints an embedded monochrome SVG as a square glyph.
// Color tints currentColor and fill. A non-positive size keeps the
// SVG's own dimensions.
func svgIcon(data string, size float32, color gui.Color) gui.View {
	return gui.Svg(gui.SvgCfg{
		SvgData:   data,
		Width:     size,
		Height:    size,
		Color:     color,
		NoAnimate: true,
		Sizing:    gui.FixedFixed,
	})
}
