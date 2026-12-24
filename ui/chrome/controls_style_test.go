package chrome

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"
	"github.com/go-gui-org/go-gui/gui/svg"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/ui/icons"
	"github.com/ilaziness/vela/ui/layout"
)

// TestControlsStyleGeometry forces every caption style on one GOOS and
// asserts PlaceInRow placement plus per-button metrics. soft.RenderToPNG
// runs so layout uses real font metrics; the PNG stays in t.TempDir.
func TestControlsStyleGeometry(t *testing.T) {
	i18n.SetLanguage(i18n.LangEn)

	cases := []struct {
		name  string
		style style
		check func(t *testing.T, bar, cluster *gui.Layout)
	}{
		{
			name:  "windows",
			style: styleWindows,
			check: func(t *testing.T, bar, cluster *gui.Layout) {
				if cluster.Shape.X+cluster.Shape.Width < bar.Shape.X+bar.Shape.Width-1 {
					t.Fatalf("windows cluster not at trailing edge: cluster.X+W=%.1f bar.X+W=%.1f",
						cluster.Shape.X+cluster.Shape.Width, bar.Shape.X+bar.Shape.Width)
				}
				minHit := mustFind(t, cluster, "chrome-min-hit")
				if minHit.Shape.Width < 44 || minHit.Shape.Width > 48 {
					t.Fatalf("windows min width=%.1f want ~46", minHit.Shape.Width)
				}
				if cluster.Shape.Width < 136 || cluster.Shape.Width > 140 {
					t.Fatalf("windows cluster width=%.1f want ~138", cluster.Shape.Width)
				}
			},
		},
		{
			name:  "darwin",
			style: styleDarwin,
			check: func(t *testing.T, bar, cluster *gui.Layout) {
				if cluster.Shape.X > bar.Shape.X+20 {
					t.Fatalf("darwin cluster not leading: cluster.X=%.1f bar.X=%.1f",
						cluster.Shape.X, bar.Shape.X)
				}
				closeLy := mustFind(t, cluster, "chrome-close")
				if closeLy.Shape.Width < 18 || closeLy.Shape.Width > 22 {
					t.Fatalf("darwin close hit width=%.1f want ~20", closeLy.Shape.Width)
				}
				disc := mustFind(t, cluster, "chrome-close-disc")
				if disc.Shape.Width < 11 || disc.Shape.Width > 13 ||
					disc.Shape.Height < 11 || disc.Shape.Height > 13 {
					t.Fatalf("darwin close disc=%.1fx%.1f want ~12x12",
						disc.Shape.Width, disc.Shape.Height)
				}
				minDisc := mustFind(t, cluster, "chrome-min-disc")
				gap := minDisc.Shape.X - (disc.Shape.X + disc.Shape.Width)
				if gap < 7 || gap > 9 {
					t.Fatalf("darwin disc gap=%.1f want ~8", gap)
				}
			},
		},
		{
			name:  "gnome",
			style: styleGNOME,
			check: func(t *testing.T, bar, cluster *gui.Layout) {
				assertTrailing(t, bar, cluster, "gnome")
				assertHitWidth(t, cluster, "gnome", 34)
			},
		},
		{
			name:  "kde",
			style: styleKDE,
			check: func(t *testing.T, bar, cluster *gui.Layout) {
				assertTrailing(t, bar, cluster, "kde")
				assertHitWidth(t, cluster, "kde", 32)
			},
		},
		{
			name:  "xfce",
			style: styleXFCE,
			check: func(t *testing.T, bar, cluster *gui.Layout) {
				assertTrailing(t, bar, cluster, "xfce")
				assertHitWidth(t, cluster, "xfce", 32)
			},
		},
		{
			name:  "cinnamon",
			style: styleCinnamon,
			check: func(t *testing.T, bar, cluster *gui.Layout) {
				assertTrailing(t, bar, cluster, "cinnamon")
				assertHitWidth(t, cluster, "cinnamon", 32)
			},
		},
		{
			name:  "linux-generic",
			style: styleLinuxGeneric,
			check: func(t *testing.T, bar, cluster *gui.Layout) {
				assertTrailing(t, bar, cluster, "linux-generic")
				assertHitWidth(t, cluster, "linux-generic", 36)
				// The generic fallback is Win11-like glyphs only, not the
				// Windows 46px flat cell.
				minHit := mustFind(t, cluster, "chrome-min-hit")
				if minHit.Shape.Width >= winControlWidth {
					t.Fatalf("linux-generic min width=%.1f should differ from windows %.1f",
						minHit.Shape.Width, winControlWidth)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.style
			w := gui.NewTestWindow(t, gui.WindowCfg{
				Width:  460,
				Height: 80,
				OnInit: func(win *gui.Window) {
					win.SetView(func(win *gui.Window) gui.View {
						th := gui.CurrentTheme()
						return gui.Row(layout.Flush(gui.ContainerCfg{
							ID:     "chrome-titlebar",
							Sizing: gui.FillFixed,
							Height: TitleBarHeight,
							Color:  th.ColorPanel,
							VAlign: gui.VAlignMiddle,
							Content: placeInRowFor(win, s, []gui.View{
								gui.Text(gui.TextCfg{Text: "Title", TextStyle: th.TextStyleBody}),
							}, true),
						}))
					})
				},
			})
			w.SetSvgParser(svg.New())
			png := filepath.Join(t.TempDir(), "chrome-controls-"+tc.name+".png")
			if err := soft.RenderToPNG(w, 2, png); err != nil {
				t.Fatal(err)
			}

			root := w.TestRender(nil)
			bar := mustFind(t, root, "chrome-titlebar")
			cluster := mustFind(t, root, "chrome-controls")
			tc.check(t, bar, cluster)
		})
	}
}

// TestCaptionIconGeometry asserts each caption icon keeps its native size
// and stays centered in the hit cell, and that maximize switches to the
// restore glyph.
func TestCaptionIconGeometry(t *testing.T) {
	i18n.SetLanguage(i18n.LangEn)

	cases := []struct {
		name       string
		style      style
		iconSize   float32
		restorable bool
	}{
		{"windows", styleWindows, winIconSize, true},
		{"gnome", styleGNOME, gnomeIconSize, true},
		{"kde", styleKDE, kdeIconSize, true},
		{"xfce", styleXFCE, xfceIconSize, true},
		{"cinnamon", styleCinnamon, cinnamonIconSize, true},
		{"linux-generic", styleLinuxGeneric, linuxGenericIconSize, true},
		{"darwin", styleDarwin, darwinLightSize, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, pngNormal := renderCaptionBar(t, tc.style, false)
			cluster := mustFind(t, w.TestRender(nil), "chrome-controls")

			if tc.style == styleDarwin {
				for _, id := range []string{"chrome-close", "chrome-min", "chrome-max"} {
					cell := mustFind(t, cluster, id)
					disc := mustFind(t, cluster, id+"-disc")
					if disc.Shape.Width != darwinLightSize || disc.Shape.Height != darwinLightSize {
						t.Fatalf("%s disc=%.1fx%.1f want %v", id, disc.Shape.Width, disc.Shape.Height, darwinLightSize)
					}
					assertCentered(t, id+"-disc", cell, disc)
					if len(disc.Children) != 0 {
						t.Fatalf("%s disc shows glyph before hover", id)
					}
				}
				return
			}

			for _, id := range []string{"chrome-min-hit", "chrome-max-hit", "chrome-close-hit"} {
				cell := mustFind(t, cluster, id)
				glyph := firstVisibleChild(t, cell)
				assertIconBox(t, id, cell, glyph, tc.iconSize)
			}

			if !tc.restorable {
				return
			}
			wMax, pngMax := renderCaptionBar(t, tc.style, true)
			clusterMax := mustFind(t, wMax.TestRender(nil), "chrome-controls")
			maxCell := mustFind(t, clusterMax, "chrome-max-hit")
			assertIconBox(t, "chrome-max-hit(restore)", maxCell, firstVisibleChild(t, maxCell), tc.iconSize)

			normal, err := os.ReadFile(pngNormal)
			if err != nil {
				t.Fatal(err)
			}
			maximized, err := os.ReadFile(pngMax)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Equal(normal, maximized) {
				t.Fatal("maximized render identical to normal; restore icon not applied")
			}
		})
	}
}

// TestDarwinHoverGlyphGeometry asserts the hover glyph fills the 12px disc.
func TestDarwinHoverGlyphGeometry(t *testing.T) {
	i18n.SetLanguage(i18n.LangEn)
	w := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  120,
		Height: 40,
		OnInit: func(win *gui.Window) {
			win.SetView(func(*gui.Window) gui.View {
				return gui.Row(layout.Flush(gui.ContainerCfg{
					ID:     "lights",
					Sizing: gui.FitFit,
					Content: []gui.View{
						darwinLight("t-close", "close", darwinClose, darwinCloseBorder, true,
							icons.CaptionMacCloseIcon(darwinGlyphCfg(darwinCloseGlyph)), nil),
						darwinLight("t-min", "min", darwinMin, darwinMinBorder, true,
							icons.CaptionMacMinimizeIcon(darwinGlyphCfg(darwinMinGlyph)), nil),
						darwinLight("t-max", "max", darwinMax, darwinMaxBorder, true,
							icons.CaptionMacMaximizeIcon(darwinGlyphCfg(darwinMaxGlyph)), nil),
					},
				}))
			})
		},
	})
	w.SetSvgParser(svg.New())
	if err := soft.RenderToPNG(w, 2, filepath.Join(t.TempDir(), "darwin-hover.png")); err != nil {
		t.Fatal(err)
	}
	root := w.TestRender(nil)
	for _, id := range []string{"t-close", "t-min", "t-max"} {
		disc := mustFind(t, root, id+"-disc")
		glyph := firstVisibleChild(t, disc)
		assertIconBox(t, id, disc, glyph, darwinGlyphSize)
	}
}

func renderCaptionBar(t *testing.T, s style, maximized bool) (*gui.Window, string) {
	t.Helper()
	w := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  460,
		Height: 80,
		OnInit: func(win *gui.Window) {
			win.SetView(func(win *gui.Window) gui.View {
				th := gui.CurrentTheme()
				return gui.Row(layout.Flush(gui.ContainerCfg{
					ID:     "chrome-titlebar",
					Sizing: gui.FillFixed,
					Height: TitleBarHeight,
					Color:  th.ColorPanel,
					VAlign: gui.VAlignMiddle,
					Content: placeInRowFor(win, s, []gui.View{
						gui.Text(gui.TextCfg{Text: "Title", TextStyle: th.TextStyleBody}),
					}, true),
				}))
			})
		},
	})
	w.SetSvgParser(svg.New())
	if maximized {
		gui.DispatchWindowState(w, true, false)
	}
	png := filepath.Join(t.TempDir(), "caption.png")
	if err := soft.RenderToPNG(w, 2, png); err != nil {
		t.Fatal(err)
	}
	return w, png
}

func firstVisibleChild(t *testing.T, cell *gui.Layout) *gui.Layout {
	t.Helper()
	for i := range cell.Children {
		if c := &cell.Children[i]; c.Shape != nil && c.Shape.Width > 0 {
			return c
		}
	}
	t.Fatalf("%s: missing icon child", cell.Shape.ID)
	return nil
}

func lastVisibleChild(t *testing.T, cell *gui.Layout) *gui.Layout {
	t.Helper()
	for i := len(cell.Children) - 1; i >= 0; i-- {
		if c := &cell.Children[i]; c.Shape != nil && c.Shape.Width > 0 {
			return c
		}
	}
	t.Fatalf("%s: missing icon child", cell.Shape.ID)
	return nil
}

func assertIconBox(t *testing.T, id string, cell, glyph *gui.Layout, size float32) {
	t.Helper()
	if glyph.Shape.Width != size || glyph.Shape.Height != size {
		t.Fatalf("%s icon=%.1fx%.1f want %v", id, glyph.Shape.Width, glyph.Shape.Height, size)
	}
	assertCentered(t, id, cell, glyph)
}

func assertCentered(t *testing.T, id string, cell, child *gui.Layout) {
	t.Helper()
	wantX := cell.Shape.X + (cell.Shape.Width-child.Shape.Width)/2
	wantY := cell.Shape.Y + (cell.Shape.Height-child.Shape.Height)/2
	if child.Shape.X != wantX || child.Shape.Y != wantY {
		t.Fatalf("%s not centered: child=(%.1f,%.1f) want=(%.1f,%.1f)",
			id, child.Shape.X, child.Shape.Y, wantX, wantY)
	}
}

// TestCaptionHoverGeometry simulates a real pointer hover over a caption
// cell and asserts the rounded/circular backgrounds: GNOME/KDE/Cinnamon
// must paint a centered disc whose width, height and radius match (so the
// highlight is actually round, not a titlebar-height capsule), while
// Windows/XFCE/generic fill the whole cell.
func TestCaptionHoverGeometry(t *testing.T) {
	i18n.SetLanguage(i18n.LangEn)

	discCases := []struct {
		name  string
		style style
		disc  float32
		hitW  float32
		icon  float32
	}{
		{"gnome", styleGNOME, gnomeHoverDisc, gnomeControlWidth, gnomeIconSize},
		{"kde", styleKDE, kdeHoverDisc, kdeControlWidth, kdeIconSize},
		{"cinnamon", styleCinnamon, cinnamonHoverDisc, cinnamonControlWidth, cinnamonIconSize},
	}
	for _, tc := range discCases {
		t.Run(tc.name, func(t *testing.T) {
			w, _ := renderCaptionBar(t, tc.style, false)
			cluster := mustFind(t, w.TestRender(nil), "chrome-controls")
			hit := mustFind(t, cluster, "chrome-max-hit")
			if _, ok := findLayout(hit, "chrome-max-hover"); ok {
				t.Fatal("hover disc present before pointer hover")
			}
			cx := hit.Shape.X + hit.Shape.Width/2
			cy := hit.Shape.Y + hit.Shape.Height/2
			w.EventFn(&gui.Event{Type: gui.EventMouseMove, MouseX: cx, MouseY: cy})
			root := w.TestRender(nil)
			if err := soft.RenderToPNG(w, 2, filepath.Join(t.TempDir(), "hover-"+tc.name+".png")); err != nil {
				t.Fatal(err)
			}
			cluster = mustFind(t, root, "chrome-controls")
			hit = mustFind(t, cluster, "chrome-max-hit")
			if hit.Shape.Width != tc.hitW {
				t.Fatalf("%s hovered hit width=%.1f want %v", tc.name, hit.Shape.Width, tc.hitW)
			}
			disc := mustFind(t, hit, "chrome-max-hover")
			if disc.Shape.Width != tc.disc || disc.Shape.Height != tc.disc {
				t.Fatalf("%s hover disc=%.1fx%.1f want %vx%v",
					tc.name, disc.Shape.Width, disc.Shape.Height, tc.disc, tc.disc)
			}
			if disc.Shape.Radius != tc.disc/2 {
				t.Fatalf("%s hover disc radius=%.1f want %v", tc.name, disc.Shape.Radius, tc.disc/2)
			}
			assertCentered(t, "chrome-max-hover", hit, disc)
			glyph := lastVisibleChild(t, hit)
			assertIconBox(t, tc.name+" hovered glyph", hit, glyph, tc.icon)
		})
	}

	fillCases := []struct {
		name  string
		style style
		hitW  float32
	}{
		{"windows", styleWindows, winControlWidth},
		{"xfce", styleXFCE, xfceControlWidth},
		{"linux-generic", styleLinuxGeneric, linuxGenericControlWidth},
	}
	for _, tc := range fillCases {
		t.Run(tc.name, func(t *testing.T) {
			w, _ := renderCaptionBar(t, tc.style, false)
			cluster := mustFind(t, w.TestRender(nil), "chrome-controls")
			hit := mustFind(t, cluster, "chrome-max-hit")
			cx := hit.Shape.X + hit.Shape.Width/2
			cy := hit.Shape.Y + hit.Shape.Height/2
			w.EventFn(&gui.Event{Type: gui.EventMouseMove, MouseX: cx, MouseY: cy})
			root := w.TestRender(nil)
			if err := soft.RenderToPNG(w, 2, filepath.Join(t.TempDir(), "hover-"+tc.name+".png")); err != nil {
				t.Fatal(err)
			}
			cluster = mustFind(t, root, "chrome-controls")
			hit = mustFind(t, cluster, "chrome-max-hit")
			if hit.Shape.Width != tc.hitW {
				t.Fatalf("%s hovered hit width=%.1f want %v", tc.name, hit.Shape.Width, tc.hitW)
			}
			if _, ok := findLayout(hit, "chrome-max-hover"); ok {
				t.Fatalf("%s unexpectedly paints a disc background", tc.name)
			}
			if hit.Shape.Color == (gui.Color{}) {
				t.Fatalf("%s hover fill missing on cell", tc.name)
			}
		})
	}
}

// TestCloseHoverAndArmedColors simulates pointer hover and press on the
// close control and asserts each look's close hover/armed background and
// glyph colors, including the theme-driven generic fallback.
func TestCloseHoverAndArmedColors(t *testing.T) {
	i18n.SetLanguage(i18n.LangEn)
	th := gui.CurrentTheme()
	white := gui.RGB(255, 255, 255)
	iconColor := th.TextStyleIconSmall.Color

	cases := []struct {
		name       string
		style      style
		useDisc    bool
		hoverBg    gui.Color
		armedBg    gui.Color
		hoverGlyph gui.Color
	}{
		{"windows", styleWindows, false, gui.Hex(winCloseHover), gui.Hex(winCloseArmed), white},
		{"gnome", styleGNOME, true, th.ColorHover, th.ColorHover, iconColor},
		{"kde", styleKDE, true, gui.Hex(kdeCloseHover), gui.Hex(kdeCloseArmed), white},
		{"xfce", styleXFCE, false, gui.Hex(xfceCloseHover), gui.Hex(xfceCloseArmed), white},
		{"cinnamon", styleCinnamon, true, gui.Hex(cinnamonCloseHover), gui.Hex(cinnamonCloseArmed), white},
		{"linux-generic", styleLinuxGeneric, false, th.ColorErrorSubtle, th.ColorErrorSubtle, iconColor},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, _ := renderCaptionBar(t, tc.style, false)
			// Keep the close press from tearing down the test window.
			w.Config.OnCloseRequest = func(*gui.Window) {}
			root := w.TestRender(nil)
			hit := mustFind(t, mustFind(t, root, "chrome-controls"), "chrome-close-hit")
			cx := hit.Shape.X + hit.Shape.Width/2
			cy := hit.Shape.Y + hit.Shape.Height/2

			bgColor := func(hit *gui.Layout) gui.Color {
				if tc.useDisc {
					return mustFind(t, hit, "chrome-close-hover").Shape.Color
				}
				return hit.Shape.Color
			}

			w.EventFn(&gui.Event{Type: gui.EventMouseMove, MouseX: cx, MouseY: cy})
			root = w.TestRender(nil)
			hit = mustFind(t, mustFind(t, root, "chrome-controls"), "chrome-close-hit")
			if got := bgColor(hit); got != tc.hoverBg {
				t.Fatalf("%s close hover bg=%v want %v", tc.name, got, tc.hoverBg)
			}
			glyph := lastVisibleChild(t, hit)
			if glyph.Shape.Color != tc.hoverGlyph {
				t.Fatalf("%s close hover glyph=%v want %v", tc.name, glyph.Shape.Color, tc.hoverGlyph)
			}

			w.EventFn(&gui.Event{Type: gui.EventMouseDown, MouseButton: gui.MouseLeft, MouseX: cx, MouseY: cy})
			root = w.TestRender(nil)
			hit = mustFind(t, mustFind(t, root, "chrome-controls"), "chrome-close-hit")
			if got := bgColor(hit); got != tc.armedBg {
				t.Fatalf("%s close armed bg=%v want %v", tc.name, got, tc.armedBg)
			}
			glyph = lastVisibleChild(t, hit)
			if glyph.Shape.Color != tc.hoverGlyph {
				t.Fatalf("%s close armed glyph=%v want %v", tc.name, glyph.Shape.Color, tc.hoverGlyph)
			}
		})
	}
}

// assertTrailing checks a caption cluster sits on the row's trailing edge.
func assertTrailing(t *testing.T, bar, cluster *gui.Layout, name string) {
	t.Helper()
	if cluster.Shape.X+cluster.Shape.Width < bar.Shape.X+bar.Shape.Width-1 {
		t.Fatalf("%s cluster not at trailing edge: cluster.X+W=%.1f bar.X+W=%.1f",
			name, cluster.Shape.X+cluster.Shape.Width, bar.Shape.X+bar.Shape.Width)
	}
}

// assertHitWidth checks every caption cell uses the look's expected width.
func assertHitWidth(t *testing.T, cluster *gui.Layout, name string, want float32) {
	t.Helper()
	for _, id := range []string{"chrome-min-hit", "chrome-max-hit", "chrome-close-hit"} {
		hit := mustFind(t, cluster, id)
		if hit.Shape.Width != want {
			t.Fatalf("%s %s width=%.1f want %v", name, id, hit.Shape.Width, want)
		}
	}
}

func mustFind(t *testing.T, root *gui.Layout, id string) *gui.Layout {
	t.Helper()
	ly, ok := findLayout(root, id)
	if !ok || ly.Shape == nil {
		t.Fatalf("missing %s", id)
	}
	return ly
}

func findLayout(ly *gui.Layout, id string) (*gui.Layout, bool) {
	if ly == nil || ly.Shape == nil {
		return nil, false
	}
	if ly.Shape.ID == id {
		return ly, true
	}
	for i := range ly.Children {
		if found, ok := findLayout(&ly.Children[i], id); ok {
			return found, true
		}
	}
	return nil, false
}
