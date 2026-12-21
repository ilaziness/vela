package sftpui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/internal/localfs"
	"github.com/ilaziness/vela/internal/sftp"
	"github.com/ilaziness/vela/ui/app"
)

func findLayoutByID(ly *gui.Layout, id string) *gui.Layout {
	if ly == nil || ly.Shape == nil {
		return nil
	}
	if ly.Shape.ID == id {
		return ly
	}
	for i := range ly.Children {
		if found := findLayoutByID(&ly.Children[i], id); found != nil {
			return found
		}
	}
	return nil
}

func paneWidths(t *testing.T, winW, winH int, remoteNames, localNames []string) (float32, float32) {
	t.Helper()
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: winW, Height: winH, State: &app.State{}})
	s := &app.SFTPState{
		RemoteDir:      "/srv",
		LocalDir:       "/home/u",
		RemoteSelected: map[string]bool{},
		LocalSelected:  map[string]bool{},
	}
	for i, n := range remoteNames {
		s.RemoteEntries = append(s.RemoteEntries, sftp.FileInfo{
			Name: n, Mode: "-rw-r--r--", Size: int64(100 + i), ModTime: "2024-01-02T03:04:05Z",
		})
	}
	for i, n := range localNames {
		s.LocalEntries = append(s.LocalEntries, localfs.Entry{
			Name: n, Path: "/home/u/" + n, Size: int64(100 + i), ModTime: "2024-01-02T03:04:05Z",
		})
	}
	tab := &app.Tab{ID: "tab1", SessID: "sess1"}
	ctrl := &app.Controller{}
	root := w.TestRender(func(win *gui.Window) gui.View {
		return panesRow(win, ctrl, tab, s)
	})
	local := findLayoutByID(root, "sftp-pane-local")
	remote := findLayoutByID(root, "sftp-pane-remote")
	if local == nil || remote == nil || local.Shape == nil || remote.Shape == nil {
		t.Fatal("missing pane layouts")
	}
	return local.Shape.Width, remote.Shape.Width
}

func TestPaneWidthsEqualAndStable(t *testing.T) {
	short := []string{"a", "b", "c"}
	long := make([]string, 3)
	for i := range long {
		long[i] = "a-very-long-file-name-that-keeps-going-" + strings.Repeat("x", 40+i*20)
	}
	many := make([]string, 60)
	for i := range many {
		many[i] = fmt.Sprintf("file-%03d-%s", i, strings.Repeat("y", i%37))
	}
	for _, win := range [][2]int{{1400, 800}, {900, 700}, {700, 600}} {
		lw1, rw1 := paneWidths(t, win[0], win[1], short, short)
		lw2, rw2 := paneWidths(t, win[0], win[1], long, long)
		lw3, rw3 := paneWidths(t, win[0], win[1], long, short)
		lw4, rw4 := paneWidths(t, win[0], win[1], many, short)
		t.Logf("win=%v short/short: local=%.1f remote=%.1f", win, lw1, rw1)
		t.Logf("win=%v long/long:   local=%.1f remote=%.1f", win, lw2, rw2)
		t.Logf("win=%v long/short:  local=%.1f remote=%.1f", win, lw3, rw3)
		t.Logf("win=%v many/short:  local=%.1f remote=%.1f", win, lw4, rw4)
		for name, pair := range map[string][2]float32{
			"short/short": {lw1, rw1},
			"long/long":   {lw2, rw2},
			"long/short":  {lw3, rw3},
			"many/short":  {lw4, rw4},
		} {
			if d := pair[0] - pair[1]; d > 1 || d < -1 {
				t.Errorf("win=%v %s: pane widths differ by %.1f (local=%.1f remote=%.1f)", win, name, d, pair[0], pair[1])
			}
		}
		if lw1 != lw2 || rw1 != rw2 || lw1 != lw4 || rw1 != rw4 {
			t.Errorf("win=%v pane widths changed with entries: (%.1f,%.1f) (%.1f,%.1f) (%.1f,%.1f)",
				win, lw1, rw1, lw2, rw2, lw4, rw4)
		}
	}
}

// TestCollapsedLocalHidesLocalAndTransfer checks the collapsed layout
// drops the local pane and the transfer column entirely.
func TestCollapsedLocalHidesLocalAndTransfer(t *testing.T) {
	const winW, winH = 1200, 800
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: winW, Height: winH, State: &app.State{}})
	s := &app.SFTPState{
		RemoteDir:      "/srv",
		LocalDir:       "/home/u",
		LocalCollapsed: true,
		RemoteSelected: map[string]bool{},
		LocalSelected:  map[string]bool{},
		RemoteEntries: []sftp.FileInfo{
			{Name: "a.txt", Mode: "-rw-r--r--", Size: 10, ModTime: "2024-01-02T03:04:05Z"},
		},
	}
	tab := &app.Tab{ID: "tab1", SessID: "sess1"}
	ctrl := &app.Controller{}
	root := w.TestRender(func(win *gui.Window) gui.View {
		return panesRow(win, ctrl, tab, s)
	})
	if findLayoutByID(root, "sftp-pane-local") != nil {
		t.Fatal("local pane should be hidden when collapsed")
	}
	if findLayoutByID(root, "sftp-transfer-col") != nil {
		t.Fatal("transfer column should be hidden when collapsed")
	}
	remote := findLayoutByID(root, "sftp-pane-remote")
	if remote == nil || remote.Shape == nil {
		t.Fatal("remote pane missing")
	}
	if findLayoutByID(root, "tipbtn-sftp-toggle-local") == nil {
		t.Fatal("toggle button missing")
	}
	// Collapsed panesRow is remote-only; it fills the SFTP half, not a
	// tiny strip.
	if remote.Shape.Width < 200 {
		t.Fatalf("remote pane too narrow: %.1f", remote.Shape.Width)
	}
}

// TestPanelFlushInBothLayouts checks the panel spans its container edge
// to edge in dual-pane and collapsed mode alike: no inner padding, the
// pane surface color, and no gap between the remote pane and the panel's
// right edge. Padding only in dual-pane made the surface inset when
// expanded but flush when collapsed, which read as a jump on toggle.
func TestPanelFlushInBothLayouts(t *testing.T) {
	const winW, winH = 1200, 800
	th := gui.CurrentTheme()
	for _, collapsed := range []bool{false, true} {
		st := &app.State{
			SFTP: map[string]*app.SFTPState{
				"sess1": {
					Status:         app.SFTPReady,
					RemoteDir:      "/srv",
					LocalDir:       "/home/u",
					LocalCollapsed: collapsed,
					RemoteSelected: map[string]bool{},
					LocalSelected:  map[string]bool{},
					RemoteEntries: []sftp.FileInfo{
						{Name: "a.txt", Mode: "-rw-r--r--", Size: 10, ModTime: "2024-01-02T03:04:05Z"},
					},
				},
			},
		}
		w := gui.NewTestWindow(t, gui.WindowCfg{Width: winW, Height: winH, State: st})
		tab := &app.Tab{ID: "tab1", SessID: "sess1"}
		root := w.TestRender(func(win *gui.Window) gui.View {
			return View(win, &app.Controller{}, tab)
		})
		panel := findLayoutByID(root, app.SFTPPanelID)
		if panel == nil || panel.Shape == nil {
			t.Fatalf("collapsed=%v: missing panel layout", collapsed)
		}
		if panel.Shape.Padding.Left != 0 || panel.Shape.Padding.Top != 0 ||
			panel.Shape.Padding.Right != 0 || panel.Shape.Padding.Bottom != 0 {
			t.Fatalf("collapsed=%v panel keeps padding %v", collapsed, panel.Shape.Padding)
		}
		if panel.Shape.Color != th.ColorPanel {
			t.Fatalf("collapsed=%v panel color = %v, want the pane's panel color %v",
				collapsed, panel.Shape.Color, th.ColorPanel)
		}
		remote := findLayoutByID(root, "sftp-pane-remote")
		if remote == nil || remote.Shape == nil {
			t.Fatalf("collapsed=%v: missing remote pane", collapsed)
		}
		// The remote pane's right edge must reach the panel's right edge.
		if gap := (panel.Shape.X + panel.Shape.Width) - (remote.Shape.X + remote.Shape.Width); gap > 0.5 || gap < -0.5 {
			t.Fatalf("collapsed=%v: remote pane right edge leaves a %.1f px gap", collapsed, gap)
		}
		if collapsed {
			// Collapsed is remote-only, so the panel width is the pane
			// width; dual-pane keeps the local pane and transfer column.
			if d := panel.Shape.Width - remote.Shape.Width; d > 0.5 || d < -0.5 {
				t.Fatalf("collapsed panel w=%.1f should equal remote pane w=%.1f",
					panel.Shape.Width, remote.Shape.Width)
			}
		}
	}
}

// TestLocalPaneFadeIn checks the expanded local pane and transfer column
// paint at the fade alpha while the fade runs, while the remote pane
// stays opaque; once the fade is gone everything paints opaque.
func TestLocalPaneFadeIn(t *testing.T) {
	const winW, winH = 1200, 800
	s := &app.SFTPState{
		RemoteDir:      "/srv",
		LocalDir:       "/home/u",
		RemoteSelected: map[string]bool{},
		LocalSelected:  map[string]bool{},
		RemoteEntries: []sftp.FileInfo{
			{Name: "a.txt", Mode: "-rw-r--r--", Size: 10, ModTime: "2024-01-02T03:04:05Z"},
		},
	}
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: winW, Height: winH, State: &app.State{}})
	tab := &app.Tab{ID: "tab1", SessID: "sess1"}
	render := func(win *gui.Window) gui.View {
		return panesRow(win, &app.Controller{}, tab, s)
	}
	opacity := func(root *gui.Layout, id string) float32 {
		t.Helper()
		ly := findLayoutByID(root, id)
		if ly == nil || ly.Shape == nil {
			t.Fatalf("%s missing", id)
		}
		return ly.Shape.Opacity
	}

	root := w.TestRender(render)
	if got := opacity(root, "sftp-pane-local"); got < 0.999 {
		t.Fatalf("resting local pane opacity = %.2f, want opaque", got)
	}
	restW := findLayoutByID(root, "sftp-pane-local").Shape.Width

	// A live fade at 0 (the tween writes LocalFade as it runs).
	animID := app.SFTPLocalFadeAnimID(tab.SessID)
	s.LocalFade = 0
	w.AnimationAdd(&gui.TweenAnimation{
		AnimID:   animID,
		From:     0,
		To:       1,
		Duration: time.Hour,
		OnValue:  func(v float32, _ *gui.Window) { s.LocalFade = v },
	})
	root = w.TestRender(render)
	if got := opacity(root, "sftp-pane-local"); got > 0.001 {
		t.Fatalf("fading local pane opacity = %.2f, want 0", got)
	}
	if got := opacity(root, "sftp-transfer-col"); got > 0.001 {
		t.Fatalf("fading transfer column opacity = %.2f, want 0", got)
	}
	// The separators belong to the same group: leaving them bright draws
	// two stray lines between transparent regions.
	for _, id := range []string{"sftp-divider-left", "sftp-divider-right"} {
		if got := opacity(root, id); got > 0.001 {
			t.Fatalf("fading %s opacity = %.2f, want 0", id, got)
		}
	}
	if got := opacity(root, "sftp-pane-remote"); got < 0.999 {
		t.Fatalf("remote pane opacity = %.2f, want opaque during the local fade", got)
	}
	// The fade wrapper must not resize the pane: only the opacity changes,
	// so the layout switch behind it is not visible as a width jump.
	if pw := findLayoutByID(root, "sftp-pane-local").Shape.Width; pw != restW {
		t.Fatalf("local pane width %.1f while fading, %.1f at rest", pw, restW)
	}

	w.AnimationRemove(animID)
	s.LocalFade = 1
	root = w.TestRender(render)
	if got := opacity(root, "sftp-pane-local"); got < 0.999 {
		t.Fatalf("local pane opacity after the fade = %.2f, want opaque", got)
	}
	if got := opacity(root, "sftp-divider-left"); got < 0.999 {
		t.Fatalf("divider opacity after the fade = %.2f, want opaque", got)
	}
}
