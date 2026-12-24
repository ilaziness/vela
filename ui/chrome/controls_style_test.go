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
			name:  "linux",
			style: styleLinux,
			check: func(t *testing.T, bar, cluster *gui.Layout) {
				if cluster.Shape.X+cluster.Shape.Width < bar.Shape.X+bar.Shape.Width-1 {
					t.Fatalf("linux cluster not at trailing edge: cluster.X+W=%.1f bar.X+W=%.1f",
						cluster.Shape.X+cluster.Shape.Width, bar.Shape.X+bar.Shape.Width)
				}
				minHit := mustFind(t, cluster, "chrome-min-hit")
				if minHit.Shape.Width < 34 || minHit.Shape.Width > 38 {
					t.Fatalf("linux min width=%.1f want ~36", minHit.Shape.Width)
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
		{"linux", styleLinux, linuxIconSize, true},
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
