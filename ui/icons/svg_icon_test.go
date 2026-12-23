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

func TestRailIconsUseCurrentColor(t *testing.T) {
	for name, svg := range map[string]string{
		"zap":             quickConnectSVG,
		"bookmark":        bookmarksSVG,
		"bot":             botSVG,
		"refresh-cw":      backupSVG,
		"wrench":          toolsSVG,
		"command":         commandSVG,
		"settings":        settingsSVG,
		"square-terminal": commandsSVG,
		"folders":         sftpSVG,
		"chart-line":      perfSVG,
		"route":           tunnelSVG,
		"arrow-up-down":   transferSVG,
	} {
		if !strings.Contains(svg, `stroke="currentColor"`) {
			t.Fatalf("%s.svg must stroke with currentColor so SvgCfg.Color can tint it", name)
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
	if len(boxes) != 14 {
		t.Fatalf("icon count = %d, want 14", len(boxes))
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
