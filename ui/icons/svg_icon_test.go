package icons

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"
	"github.com/go-gui-org/go-gui/gui/svg"
)

func TestPaperclipUsesCurrentColor(t *testing.T) {
	if !strings.Contains(paperclipSVG, `stroke="currentColor"`) {
		t.Fatal(`paperclip.svg must stroke with currentColor so SvgCfg.Color can tint it`)
	}
}

func TestIconsUseCurrentColor(t *testing.T) {
	strokeIcons := map[string]string{
		"zap":              quickConnectSVG,
		"bookmark":         bookmarksSVG,
		"bot":              botSVG,
		"refresh-cw":       backupSVG,
		"wrench":           toolsSVG,
		"command":          commandSVG,
		"settings":         settingsSVG,
		"square-terminal":  commandsSVG,
		"folders":          sftpSVG,
		"chart-line":       perfSVG,
		"route":            tunnelSVG,
		"arrow-up-down":    transferSVG,
		"win-min":          winMinSVG,
		"win-max":          winMaxSVG,
		"win-restore":      winRestoreSVG,
		"win-close":        winCloseSVG,
		"gnome-max":        gnomeMaxSVG,
		"gnome-restore":    gnomeRestoreSVG,
		"gnome-close":      gnomeCloseSVG,
		"kde-min":          kdeMinSVG,
		"kde-max":          kdeMaxSVG,
		"kde-restore":      kdeRestoreSVG,
		"kde-close":        kdeCloseSVG,
		"xfce-max":         xfceMaxSVG,
		"xfce-restore":     xfceRestoreSVG,
		"xfce-close":       xfceCloseSVG,
		"cinnamon-min":     cinnamonMinSVG,
		"cinnamon-max":     cinnamonMaxSVG,
		"cinnamon-restore": cinnamonRestoreSVG,
		"cinnamon-close":   cinnamonCloseSVG,
		"generic-min":      genericMinSVG,
		"generic-max":      genericMaxSVG,
		"generic-restore":  genericRestoreSVG,
		"generic-close":    genericCloseSVG,
		"mac-close":        macCloseSVG,
		"mac-min":          macMinSVG,
	}
	for name, svg := range strokeIcons {
		if !strings.Contains(svg, `stroke="currentColor"`) {
			t.Fatalf("%s.svg must stroke with currentColor so SvgCfg.Color can tint it", name)
		}
	}

	fillIcons := map[string]string{
		"gnome-min": gnomeMinSVG,
		"xfce-min":  xfceMinSVG,
		"mac-max":   macMaxSVG,
		"mcp":       mcpSVG,
	}
	for name, svg := range fillIcons {
		if !strings.Contains(svg, `fill="currentColor"`) {
			t.Fatalf("%s.svg must fill with currentColor so SvgCfg.Color can tint it", name)
		}
	}
}

func TestSVGIconSize(t *testing.T) {
	const size = 18
	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  64,
		Height: 64,
		OnInit: func(w *gui.Window) {
			w.SetView(func(*gui.Window) gui.View {
				toolCfg := RailIconCfg{Size: size, Color: gui.White}
				return gui.Row(gui.ContainerCfg{
					ID:     "svg-icons",
					Sizing: gui.FitFit,
					Content: []gui.View{
						PaperclipIcon(PaperclipIconCfg{Size: size, Color: gui.White}),
						DockerIcon(DockerIconCfg{Size: size, Color: gui.White}),
						QuickConnectIcon(toolCfg),
						BookmarksIcon(toolCfg),
						BotIcon(toolCfg),
						BackupIcon(toolCfg),
						ToolsIcon(toolCfg),
						CommandPaletteIcon(toolCfg),
						SettingsIcon(toolCfg),
						CommandsIcon(toolCfg),
						SFTPIcon(toolCfg),
						PerfIcon(toolCfg),
						TunnelIcon(toolCfg),
						TransferIcon(toolCfg),
						MCPIcon(toolCfg),
						CaptionWinMinimizeIcon(CaptionIconCfg{Size: size, Color: gui.White}),
						CaptionWinMaximizeIcon(CaptionIconCfg{Size: size, Color: gui.White}),
						CaptionWinRestoreIcon(CaptionIconCfg{Size: size, Color: gui.White}),
						CaptionWinCloseIcon(CaptionIconCfg{Size: size, Color: gui.White}),
						CaptionGnomeMinimizeIcon(CaptionIconCfg{Size: size, Color: gui.White}),
						CaptionGnomeMaximizeIcon(CaptionIconCfg{Size: size, Color: gui.White}),
						CaptionGnomeRestoreIcon(CaptionIconCfg{Size: size, Color: gui.White}),
						CaptionGnomeCloseIcon(CaptionIconCfg{Size: size, Color: gui.White}),
						CaptionKDEMinimizeIcon(CaptionIconCfg{Size: size, Color: gui.White}),
						CaptionKDEMaximizeIcon(CaptionIconCfg{Size: size, Color: gui.White}),
						CaptionKDERestoreIcon(CaptionIconCfg{Size: size, Color: gui.White}),
						CaptionKDECloseIcon(CaptionIconCfg{Size: size, Color: gui.White}),
						CaptionXFCEMinimizeIcon(CaptionIconCfg{Size: size, Color: gui.White}),
						CaptionXFCEMaximizeIcon(CaptionIconCfg{Size: size, Color: gui.White}),
						CaptionXFCERestoreIcon(CaptionIconCfg{Size: size, Color: gui.White}),
						CaptionXFCECloseIcon(CaptionIconCfg{Size: size, Color: gui.White}),
						CaptionCinnamonMinimizeIcon(CaptionIconCfg{Size: size, Color: gui.White}),
						CaptionCinnamonMaximizeIcon(CaptionIconCfg{Size: size, Color: gui.White}),
						CaptionCinnamonRestoreIcon(CaptionIconCfg{Size: size, Color: gui.White}),
						CaptionCinnamonCloseIcon(CaptionIconCfg{Size: size, Color: gui.White}),
						CaptionGenericMinimizeIcon(CaptionIconCfg{Size: size, Color: gui.White}),
						CaptionGenericMaximizeIcon(CaptionIconCfg{Size: size, Color: gui.White}),
						CaptionGenericRestoreIcon(CaptionIconCfg{Size: size, Color: gui.White}),
						CaptionGenericCloseIcon(CaptionIconCfg{Size: size, Color: gui.White}),
						CaptionMacCloseIcon(CaptionIconCfg{Size: size, Color: gui.White}),
						CaptionMacMinimizeIcon(CaptionIconCfg{Size: size, Color: gui.White}),
						CaptionMacMaximizeIcon(CaptionIconCfg{Size: size, Color: gui.White}),
					},
				})
			})
		},
	})
	win.SetSvgParser(svg.New())
	png := filepath.Join(t.TempDir(), "svg-icons.png")
	if err := soft.RenderToPNG(win, 2, png); err != nil {
		t.Fatal(err)
	}
	root := win.TestRender(nil)
	row, ok := findShape(root, "svg-icons")
	if !ok {
		t.Fatal("missing svg-icons")
	}
	var boxes []gui.Layout
	for i := range row.Children {
		if row.Children[i].Shape != nil && row.Children[i].Shape.Width > 0 {
			boxes = append(boxes, row.Children[i])
		}
	}
	if len(boxes) != 42 {
		t.Fatalf("icon count = %d, want 42", len(boxes))
	}
	for _, ly := range boxes {
		if ly.Shape.Width != size || ly.Shape.Height != size {
			t.Fatalf("icon size = %.1fx%.1f, want %v", ly.Shape.Width, ly.Shape.Height, size)
		}
	}
	t.Logf("paperclip x=%.1f y=%.1f w=%.1f h=%.1f",
		boxes[0].Shape.X, boxes[0].Shape.Y, boxes[0].Shape.Width, boxes[0].Shape.Height)
}

func findShape(ly *gui.Layout, id string) (*gui.Layout, bool) {
	if ly == nil || ly.Shape == nil {
		return nil, false
	}
	if ly.Shape.ID == id {
		return ly, true
	}
	for i := range ly.Children {
		if found, ok := findShape(&ly.Children[i], id); ok {
			return found, true
		}
	}
	return nil, false
}
