package sftpui

import (
	"testing"
	"time"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/svg"

	"github.com/ilaziness/vela/internal/sftp"
	"github.com/ilaziness/vela/ui/app"
)

func TestRemotePathOf(t *testing.T) {
	s := &app.SFTPState{RemoteDir: "/home/u"}
	if got := remotePathOf(s, "f.txt"); got != "/home/u/f.txt" {
		t.Fatalf("remotePathOf = %q", got)
	}
	s.RemoteDir = "/"
	if got := remotePathOf(s, "f.txt"); got != "/f.txt" {
		t.Fatalf("remotePathOf root = %q", got)
	}
	s.RemoteDir = "/home/u/"
	if got := remotePathOf(s, "f.txt"); got != "/home/u/f.txt" {
		t.Fatalf("remotePathOf trailing slash = %q", got)
	}
}

func TestOnRowActivate(t *testing.T) {
	var last string
	var at time.Time
	fired := 0
	fn := func() { fired++ }

	// First click only records.
	onRowActivate(&last, &at, "a", fn)
	if fired != 0 {
		t.Fatal("single click fired")
	}
	// Second click on the same row within the window fires once.
	onRowActivate(&last, &at, "a", fn)
	if fired != 1 {
		t.Fatalf("double click fired %d times", fired)
	}
	// A different row resets tracking.
	onRowActivate(&last, &at, "b", fn)
	onRowActivate(&last, &at, "b", fn)
	if fired != 2 {
		t.Fatalf("second double click fired %d times", fired)
	}
}

func TestFormatSizeModTime(t *testing.T) {
	if got := formatSize(0); got == "" {
		t.Fatal("formatSize(0) empty")
	}
	if got := formatSize(-1); got != "" {
		t.Fatalf("formatSize(-1) = %q", got)
	}
	if got := formatEntrySize(true, 4096); got != "-" {
		t.Fatalf("formatEntrySize(dir) = %q", got)
	}
	if got := formatEntrySize(false, 1024); got == "" || got == "-" {
		t.Fatalf("formatEntrySize(file) = %q", got)
	}
	if got := formatModTime(""); got != "" {
		t.Fatalf("formatModTime empty = %q", got)
	}
	if got := formatModTime("not-a-time"); got != "not-a-time" {
		t.Fatalf("formatModTime passthrough = %q", got)
	}
	if got := formatModTime("2024-01-02T03:04:05Z"); got == "" {
		t.Fatal("formatModTime valid = empty")
	}
}

// TestPaneBusyOverlay checks each pane dims under a spinner while its
// listing or an operation is in flight, and stays undimmed when idle.
func TestPaneBusyOverlay(t *testing.T) {
	const winW, winH = 1200, 800
	cases := []struct {
		name       string
		mutate     func(*app.SFTPState)
		wantRemote bool
		wantLocal  bool
	}{
		{"idle", func(*app.SFTPState) {}, false, false},
		{"remote listing", func(s *app.SFTPState) { s.RemoteNav = "/srv" }, true, false},
		{"local listing", func(s *app.SFTPState) { s.LocalNav = "/home/u" }, false, true},
		{"remote op", func(s *app.SFTPState) { s.RemoteBusy = "busy" }, true, false},
		{"local op", func(s *app.SFTPState) { s.LocalBusy = "busy" }, false, true},
	}
	for _, tc := range cases {
		s := &app.SFTPState{
			RemoteDir:      "/srv",
			LocalDir:       "/home/u",
			RemoteSelected: map[string]bool{},
			LocalSelected:  map[string]bool{},
			RemoteEntries: []sftp.FileInfo{
				{Name: "a.txt", Mode: "-rw-r--r--", Size: 10, ModTime: "2024-01-02T03:04:05Z"},
			},
		}
		tc.mutate(s)
		w := gui.NewTestWindow(t, gui.WindowCfg{Width: winW, Height: winH, State: &app.State{}})
		// Tests have no backend, so the built-in SVG parser (installed by
		// the real backends) must be set by hand for the spinner to lay out.
		w.SetSvgParser(svg.New())
		tab := &app.Tab{ID: "tab1", SessID: "sess1"}
		root := w.TestRender(func(win *gui.Window) gui.View {
			return panesRow(win, &app.Controller{}, tab, s)
		})
		for _, pane := range []struct {
			remote bool
			want   bool
		}{{true, tc.wantRemote}, {false, tc.wantLocal}} {
			id := paneID(pane.remote) + "-list-busy"
			overlay := findLayoutByID(root, id)
			if pane.want {
				if overlay == nil || overlay.Shape == nil {
					t.Fatalf("%s: %s overlay missing", tc.name, id)
				}
				stack := findLayoutByID(root, paneID(pane.remote)+"-list-stack")
				if stack == nil || stack.Shape == nil {
					t.Fatalf("%s: %s stack missing", tc.name, id)
				}
				// The overlay covers exactly the list area, so the pane
				// never looks half-dimmed.
				if overlay.Shape.X != stack.Shape.X || overlay.Shape.Y != stack.Shape.Y ||
					overlay.Shape.Width != stack.Shape.Width || overlay.Shape.Height != stack.Shape.Height {
					t.Fatalf("%s: overlay %v does not cover list %v",
						tc.name, overlay.Shape, stack.Shape)
				}
				if findLayoutByID(root, id+"-spin") == nil {
					t.Fatalf("%s: %s spinner missing", tc.name, id)
				}
			} else if overlay != nil {
				t.Fatalf("%s: unexpected %s overlay", tc.name, id)
			}
		}
	}
}

// TestPanelFirstLoadSpinner checks the whole-panel first load renders a
// spinner instead of a bare text label.
func TestPanelFirstLoadSpinner(t *testing.T) {
	st := &app.State{SFTP: map[string]*app.SFTPState{
		"sess1": {Status: app.SFTPLoading, RemoteSelected: map[string]bool{}, LocalSelected: map[string]bool{}},
	}}
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 1200, Height: 800, State: st})
	w.SetSvgParser(svg.New())
	tab := &app.Tab{ID: "tab1", SessID: "sess1"}
	root := w.TestRender(func(win *gui.Window) gui.View {
		return View(win, &app.Controller{}, tab)
	})
	loading := findLayoutByID(root, "sftp-panel-loading")
	if loading == nil || loading.Shape == nil {
		t.Fatal("panel loading view missing")
	}
	if findLayoutByID(root, "sftp-panel-loading-spin") == nil {
		t.Fatal("panel loading spinner missing")
	}
	// Centered in the panel rather than pinned to the top-left.
	if loading.Shape.X != 0 || loading.Shape.Y != 0 ||
		loading.Shape.Width != 1200 || loading.Shape.Height != 800 {
		t.Fatalf("loading view shape = %v, want the full stage", loading.Shape)
	}
}
