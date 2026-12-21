// Minimal repro: floating copy buttons of a scrollable Markdown view are
// painted outside the scroll viewport, over the fixed layers above and below.
//
// Layout: fixed-size window with three vertical blocks.
//   - top: fixed-height block (a layer the copy buttons must not cover)
//   - middle: scrollable Markdown, taller than the viewport, with the
//     document copy button (top-right) and one code block copy button
//   - bottom: fixed-height block (the other layer they must not cover)
//
// Scroll the middle region and watch where the floating copy buttons land.
//
//	cd example/markdown-scroll && go run .
package main

import (
	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend"
)

const (
	windowWidth  = 560
	windowHeight = 460
	topHeight    = 64
	bottomHeight = 104
)

const markdownSource = `# Markdown in a scroll container

The floating copy button in the top-right corner copies the whole source to
the clipboard. Scroll the middle region: both this button and the code block
copy button must stay clipped to the scroll viewport.

~~~go
package main

func main() {
	println("copy me")
}
~~~

A paragraph after the code block. Keep scrolling and check whether the copy
buttons are painted outside the middle region, over the fixed top or bottom
layer. This text only exists to make the document taller than the viewport,
so it is repeated a few times:

The document is taller than the viewport. The document is taller than the
viewport. The document is taller than the viewport. The document is taller
than the viewport. The document is taller than the viewport. The document is
taller than the viewport. The document is taller than the viewport.

The end of the document.

~~~bash
echo "last code block at the bottom"
~~~
`

func main() {
	gui.SetTheme(gui.ThemeDark)

	w := gui.NewWindow(gui.WindowCfg{
		Title:  "Markdown scroll copy-button bleed repro",
		Width:  windowWidth,
		Height: windowHeight,
		OnInit: func(w *gui.Window) { w.SetView(mainView) },
	})
	backend.Run(w)
}

func mainView(w *gui.Window) gui.View {
	th := gui.CurrentTheme()

	return gui.Column(gui.ContainerCfg{
		Sizing:  gui.FillFill,
		Color:   th.ColorBackground,
		Padding: gui.PaddingSmall,
		Spacing: gui.SpacingSmall,
		Content: []gui.View{
			titleBlock(th),
			markdownBlock(w, th),
			bottomBlock(th),
		},
	})
}

// titleBlock is the fixed top layer; it never scrolls.
func titleBlock(th gui.Theme) gui.View {
	return gui.Column(gui.ContainerCfg{
		ID:      "top-title",
		Sizing:  gui.FillFixed,
		Height:  topHeight,
		Color:   th.ColorPanel,
		Padding: gui.PaddingMedium,
		Radius:  gui.RadiusSmall,
		Content: []gui.View{
			gui.Text(gui.TextCfg{
				Text:      "Fixed top layer (copy buttons must not cover this)",
				TextStyle: th.TextStyleTitle,
			}),
		},
	})
}

// markdownBlock is the scrollable middle region; it fills the leftover height.
func markdownBlock(w *gui.Window, th gui.Theme) gui.View {
	return gui.Column(gui.ContainerCfg{
		ID:         "markdown-scroll",
		Sizing:     gui.FillFill,
		Scrollable: true,
		Color:      th.ColorBackground,
		Radius:     gui.RadiusSmall,
		Content: []gui.View{
			w.Markdown(gui.MarkdownCfg{
				ID:     "markdown-doc",
				Source: markdownSource,
			}),
		},
	})
}

// bottomBlock is the fixed bottom layer; it never scrolls.
func bottomBlock(th gui.Theme) gui.View {
	return gui.Column(gui.ContainerCfg{
		ID:      "bottom-example",
		Sizing:  gui.FillFixed,
		Height:  bottomHeight,
		Color:   th.ColorPanel,
		Padding: gui.PaddingMedium,
		Radius:  gui.RadiusSmall,
		Content: []gui.View{
			gui.Text(gui.TextCfg{
				Text:      "Fixed bottom layer (copy buttons must not cover this)",
				TextStyle: th.TextStyleTitle,
			}),
		},
	})
}
