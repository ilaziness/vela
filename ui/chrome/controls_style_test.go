package chrome

import (
	"path/filepath"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"

	"github.com/ilaziness/vela/internal/i18n"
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
