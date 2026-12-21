package shell_test

import (
	"strings"
	"testing"

	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/internal/sftp"
	"github.com/ilaziness/vela/internal/termio"
	"github.com/ilaziness/vela/ui/app"
	"github.com/ilaziness/vela/ui/layout"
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

	// Start dual-pane like the real flow (LocalCollapsed is not
	// persisted): the collapsed width is derived from the stage, which
	// the dual-pane frame reports.
	w.TestRender(render)
	st.SFTP["s1"].LocalCollapsed = true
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
	if panel.Shape.Padding.Left != 0 || panel.Shape.Padding.Top != 0 ||
		panel.Shape.Padding.Right != 0 || panel.Shape.Padding.Bottom != 0 {
		t.Fatalf("collapsed panel keeps inner padding %v, which paints a frame around the pane",
			panel.Shape.Padding)
	}
	// The collapsed panel is the remote pane itself: no darker frame
	// and no extra column of padding around it.
	remote, rok := findID(root, "sftp-pane-remote")
	if !rok || remote.Shape == nil {
		t.Fatal("missing remote pane while collapsed")
	}
	if d := panel.Shape.Width - remote.Shape.Width; d > 0.5 || d < -0.5 {
		t.Fatalf("collapsed panel w=%.1f should equal the remote pane w=%.1f",
			panel.Shape.Width, remote.Shape.Width)
	}
	collapsedRemoteW := remote.Shape.Width
	// A long remote name must not widen the pane: the width is fixed
	// from the dual-pane split, not measured from the rows.
	st.SFTP["s1"].RemoteEntries = append(st.SFTP["s1"].RemoteEntries,
		sftp.FileInfo{Name: strings.Repeat("another-very-long-name-", 6), Mode: "-rw-rw-r--", Size: 1, ModTime: "2024-01-02T03:04:05Z"})
	root = w.TestRender(render)
	cell, ok = findID(root, "pane-cell-t1-0")
	remote, rok = findID(root, "sftp-pane-remote")
	if !ok || !rok || cell.Shape == nil || remote.Shape == nil {
		t.Fatal("missing layouts after adding a long entry")
	}
	if d := remote.Shape.Width - collapsedRemoteW; d > 1 || d < -1 {
		t.Fatalf("long entry changed the collapsed pane width by %.1f (%.1f -> %.1f)",
			d, collapsedRemoteW, remote.Shape.Width)
	}
	// The terminal must keep roughly half the stage; a content-driven
	// pane used to squeeze it to a sliver.
	if cell.Shape.Width < 0.45*(cell.Shape.Width+remote.Shape.Width) {
		t.Fatalf("terminal squeezed to %.1f while collapsed pane is %.1f",
			cell.Shape.Width, remote.Shape.Width)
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
	// Dual-pane is flush too: padding here would inset the surface
	// when expanded and leave it flush when collapsed, which reads as
	// a jump on toggle.
	if panel.Shape.Padding.Left != 0 || panel.Shape.Padding.Top != 0 ||
		panel.Shape.Padding.Right != 0 || panel.Shape.Padding.Bottom != 0 {
		t.Fatalf("expanded panel keeps inner padding %v", panel.Shape.Padding)
	}
	// Expanding restores the dual-pane remote width, which must equal
	// the collapsed one so the pane never resizes across a toggle.
	remote, _ = findID(root, "sftp-pane-remote")
	if d := remote.Shape.Width - collapsedRemoteW; d > 1 || d < -1 {
		t.Fatalf("remote pane jumped %.1f on expand (collapsed=%.1f expanded=%.1f)",
			d, collapsedRemoteW, remote.Shape.Width)
	}
}

// TestSFTPCollapseWaitsForFadeOut checks collapsing fades the local pane
// out before the layout switches to remote-only, so the pane never blinks
// away while its neighbour keeps its position.
func TestSFTPCollapseWaitsForFadeOut(t *testing.T) {
	i18n.SetLanguage("en")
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
				LocalDir:       "/home/u",
				LocalFade:      1,
				RemoteSelected: map[string]bool{},
				LocalSelected:  map[string]bool{},
				RemoteEntries: []sftp.FileInfo{
					{Name: "a.txt", Mode: "-rw-r--r--", Size: 10, ModTime: "2024-01-02T03:04:05Z"},
				},
			},
		},
	}
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 1400, Height: 800, State: st})
	ctrl := &app.Controller{}
	render := func(win *gui.Window) gui.View {
		return shell.Root(win, ctrl, shell.Chrome{})
	}
	w.TestRender(render)

	ctrl.SFTPToggleLocalPane(w, "s1")
	// Halfway through the fade the pane is still mounted and dimmed.
	w.TestStep(layout.FadeDuration / 2)
	root := w.TestRender(nil)
	local, ok := findID(root, "sftp-pane-local")
	if !ok || local.Shape == nil {
		t.Fatal("local pane unmounted before the collapse fade finished")
	}
	if got := local.Shape.Opacity; got < 0.2 || got > 0.8 {
		t.Fatalf("mid fade local pane opacity = %.2f, want a partial fade", got)
	} else {
		t.Logf("mid fade local pane opacity = %.2f", got)
	}
	// Once the fade lands the collapsed layout takes over.
	w.TestStep(layout.FadeDuration)
	root = w.TestRender(nil)
	if _, ok := findID(root, "sftp-pane-local"); ok {
		t.Fatal("local pane still mounted after the collapse landed")
	}
	cell, cok := findID(root, "pane-cell-t1-0")
	panel, pok := findID(root, app.SFTPPanelID)
	if !cok || !pok || cell.Shape == nil || panel.Shape == nil {
		t.Fatal("missing terminal cell or sftp panel after the collapse")
	}
	if panel.Shape.X < cell.Shape.X+cell.Shape.Width-2 {
		t.Fatal("collapsed SFTP should sit beside the terminal")
	}
}

// TestSFTPRemotePaneWidthStableAcrossToggle checks that toggling the
// local pane never resizes the remote pane at any window width. The
// collapsed layout keeps the dual-pane remote width, so the space the
// local pane and transfer column gave up goes to the terminal instead
// of widening the remote pane.
func TestSFTPRemotePaneWidthStableAcrossToggle(t *testing.T) {
	i18n.SetLanguage("en")
	for _, winW := range []int{1400, 1088, 900} {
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
					RemoteDir:      "/home/test/go",
					LocalDir:       "/home/u",
					RemoteSelected: map[string]bool{},
					LocalSelected:  map[string]bool{},
					RemoteEntries: []sftp.FileInfo{
						{Name: "bin", Mode: "drwxrwxr-x", IsDir: true, ModTime: "2024-01-02T03:04:05Z"},
					},
				},
			},
		}
		w := gui.NewTestWindow(t, gui.WindowCfg{Width: winW, Height: 800, State: st})
		render := func(win *gui.Window) gui.View {
			return shell.Root(win, &app.Controller{}, shell.Chrome{})
		}
		measure := func() (float32, float32) {
			root := w.TestRender(render)
			remote, rok := findID(root, "sftp-pane-remote")
			cell, cok := findID(root, "pane-cell-t1-0")
			if !rok || !cok || remote.Shape == nil || cell.Shape == nil {
				t.Fatalf("w=%d missing remote pane or terminal cell", winW)
			}
			return remote.Shape.Width, cell.Shape.Width
		}
		dualW, _ := measure()
		st.SFTP["s1"].LocalCollapsed = true
		collapsedW, termW := measure()
		t.Logf("w=%d dual remote=%.1f collapsed remote=%.1f terminal=%.1f",
			winW, dualW, collapsedW, termW)
		if d := collapsedW - dualW; d > 1 || d < -1 {
			t.Errorf("w=%d remote pane jumped %.1f on collapse (dual=%.1f collapsed=%.1f)",
				winW, d, dualW, collapsedW)
		}
		st.SFTP["s1"].LocalCollapsed = false
		backW, _ := measure()
		if d := backW - dualW; d > 1 || d < -1 {
			t.Errorf("w=%d remote pane changed on expand %.1f (dual=%.1f expanded=%.1f)",
				winW, d, dualW, backW)
		}
	}
}

// TestSFTPCollapsedWidthBoundedByWindow checks a stale stage width (the
// recorded value lags a window resize by one frame) cannot squeeze the
// terminal to a sliver. The collapsed width is bounded by the window
// width, so the worst case is one frame of a slightly-off split rather
// than a collapsed terminal.
func TestSFTPCollapsedWidthBoundedByWindow(t *testing.T) {
	i18n.SetLanguage("en")
	const winW = 900
	// Real stage is ~837 at this window; 2000 is a value left over from
	// a much wider window.
	st := &app.State{
		SFTPStageWidth: 2000,
		ActiveTab:      "t1",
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
				LocalDir:       "/home/u",
				LocalCollapsed: true,
				RemoteSelected: map[string]bool{},
				LocalSelected:  map[string]bool{},
				RemoteEntries: []sftp.FileInfo{
					{Name: "a.txt", Mode: "-rw-r--r--", Size: 10, ModTime: "2024-01-02T03:04:05Z"},
				},
			},
		},
	}
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: winW, Height: 800, State: st})
	root := w.TestRender(func(win *gui.Window) gui.View {
		return shell.Root(win, &app.Controller{}, shell.Chrome{})
	})
	cell, cok := findID(root, "pane-cell-t1-0")
	remote, rok := findID(root, "sftp-pane-remote")
	if !cok || !rok || cell.Shape == nil || remote.Shape == nil {
		t.Fatal("missing terminal cell or remote pane")
	}
	t.Logf("stale stage=2000 term=%.1f remote=%.1f", cell.Shape.Width, remote.Shape.Width)
	if cell.Shape.Width < 0.4*float32(winW) {
		t.Fatalf("stale stage width squeezed the terminal to %.1f of %d", cell.Shape.Width, winW)
	}
	if remote.Shape.Width > float32(winW)/2 {
		t.Fatalf("collapsed pane w=%.1f exceeds half the window", remote.Shape.Width)
	}
}
