package shell_test

import (
	"strings"
	"testing"

	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/internal/sftp"
	"github.com/ilaziness/vela/internal/termio"
	"github.com/ilaziness/vela/ui/app"
	"github.com/ilaziness/vela/ui/shell"
)

// TestSFTPCollapseLayout checks the shell branch itself: collapsed SFTP
// sits to the right of the terminal cell, expanded SFTP stacks on top
// of it. A long remote name must not push the terminal into a sliver.
func TestSFTPCollapseLayout(t *testing.T) {
	i18n.SetLanguage("en")
	const winW = 1400
	long := "very-long-remote-name-" + strings.Repeat("x", 80)
	st := &app.State{
		ActiveTab: "t1",
		Tabs: []app.Tab{{
			ID: "t1", Kind: app.TabSession, SessID: "s1",
			Status: app.TabStatusConnected, Protocol: termio.ProtocolSSH,
			SFTPOpen: true,
			Panes: []app.Pane{{
				SessID: "s1", Status: app.TabStatusConnected, Protocol: termio.ProtocolSSH,
			}},
		}},
		SFTP: map[string]*app.SFTPState{
			"s1": {
				Status:         app.SFTPReady,
				RemoteDir:      "/srv",
				LocalCollapsed: true,
				RemoteSelected: map[string]bool{},
				LocalSelected:  map[string]bool{},
				RemoteEntries: []sftp.FileInfo{{
					Name: long, Mode: "-rw-r--r--", Size: 10, ModTime: "2024-01-02T03:04:05Z",
				}},
			},
		},
	}
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: winW, Height: 800, State: st})
	render := func(win *gui.Window) gui.View {
		return shell.Root(win, &app.Controller{}, shell.Chrome{})
	}

	root := w.TestRender(render)
	cell, ok := findID(root, "pane-cell-t1-0")
	panel, pok := findID(root, app.SFTPPanelID)
	if !ok || !pok || cell.Shape == nil || panel.Shape == nil {
		t.Fatal("missing terminal cell or sftp panel")
	}
	t.Logf("collapsed cell x=%.1f w=%.1f panel x=%.1f w=%.1f",
		cell.Shape.X, cell.Shape.Width, panel.Shape.X, panel.Shape.Width)
	if _, ok := findID(root, "sftp-pane-local"); ok {
		t.Fatal("local pane visible while collapsed")
	}
	if _, ok := findID(root, "sftp-transfer-col"); ok {
		t.Fatal("transfer column visible while collapsed")
	}
	if panel.Shape.X < cell.Shape.X+cell.Shape.Width-2 {
		t.Fatal("collapsed SFTP should sit to the right of the terminal, not on top of it")
	}
	if d := cell.Shape.Width - panel.Shape.Width; d > 8 || d < -8 {
		t.Fatalf("collapsed halves differ by %.1f (cell=%.1f panel=%.1f)", d, cell.Shape.Width, panel.Shape.Width)
	}

	st.SFTP["s1"].LocalCollapsed = false
	root = w.TestRender(render)
	cell, ok = findID(root, "pane-cell-t1-0")
	panel, pok = findID(root, app.SFTPPanelID)
	if !ok || !pok || cell.Shape == nil || panel.Shape == nil {
		t.Fatal("missing layouts after expand")
	}
	t.Logf("expanded cell x=%.1f w=%.1f panel x=%.1f w=%.1f",
		cell.Shape.X, cell.Shape.Width, panel.Shape.X, panel.Shape.Width)
	if _, ok := findID(root, "sftp-pane-local"); !ok {
		t.Fatal("local pane missing while expanded")
	}
	if panel.Shape.X > cell.Shape.X+2 || panel.Shape.Width < cell.Shape.Width-2 {
		t.Fatal("expanded SFTP should stack over the terminal cell")
	}
}
