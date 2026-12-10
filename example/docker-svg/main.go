// Minimal repro: Docker logo SVG (Simple Icons) renders as a broken
// blob / solid square in go-gui, while browsers and other SVG viewers
// show the correct whale + containers mark.
//
//	cd example/docker-svg && go run .
//
// Soft-render PNG (no window):
//
//	go test -run TestDockerSVGShot -v
package main

import (
	_ "embed"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend"
)

//go:embed docker.svg
var dockerSVG string

func main() {
	gui.SetTheme(gui.ThemeDark)
	w := gui.NewWindow(gui.WindowCfg{
		Title:  "go-gui docker.svg repro",
		Width:  560,
		Height: 520,
		OnInit: func(w *gui.Window) { w.SetView(mainView) },
	})
	backend.Run(w)
}

func mainView(w *gui.Window) gui.View {
	th := gui.CurrentTheme()
	fg := th.TextStyleIconLarge.Color

	row := func(label string, size float32, withColor bool) gui.View {
		cfg := gui.SvgCfg{
			SvgData:   dockerSVG,
			Width:     size,
			Height:    size,
			NoAnimate: true,
			Sizing:    gui.FixedFixed,
		}
		if withColor {
			cfg.Color = fg
		}
		return gui.Row(gui.ContainerCfg{
			Sizing:  gui.FillFit,
			Spacing: gui.SpacingMedium,
			VAlign:  gui.VAlignMiddle,
			Content: []gui.View{
				gui.Column(gui.ContainerCfg{
					Sizing: gui.FixedFit,
					Width:  160,
					Content: []gui.View{
						gui.Text(gui.TextCfg{
							Text:      label,
							TextStyle: th.TextStyleSecondary,
						}),
					},
				}),
				gui.Svg(cfg),
			},
		})
	}

	return gui.Column(gui.ContainerCfg{
		Sizing:  gui.FillFill,
		Color:   th.ColorBackground,
		Padding: gui.PadAll(20),
		Spacing: gui.SpacingLarge,
		Content: []gui.View{
			gui.Text(gui.TextCfg{
				Text:      "Docker SVG (Simple Icons path) — expected: whale + boxes",
				TextStyle: th.TextStyleTitle,
			}),
			gui.Text(gui.TextCfg{
				Text:      "If you see a solid blob / jagged square, SVG tessellation is wrong.",
				TextStyle: th.TextStyleSecondary,
			}),
			row("24px + Color", 24, true),
			row("48px + Color", 48, true),
			row("96px + Color", 96, true),
			row("96px no Color", 96, false),
			gui.Text(gui.TextCfg{
				Text:      "Open docker.svg in a browser to compare the reference shape.",
				TextStyle: th.TextStyleSecondary,
			}),
		},
	})
}
