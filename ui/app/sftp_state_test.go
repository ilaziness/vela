package app

import (
	"os"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"go.uber.org/zap"

	"github.com/ilaziness/vela/internal/localfs"
	"github.com/ilaziness/vela/internal/sftp"
	"github.com/ilaziness/vela/internal/termio"
	"github.com/ilaziness/vela/internal/transfer"
	"github.com/ilaziness/vela/ui/layout"
	"github.com/ilaziness/vela/ui/protocol"
	sshui "github.com/ilaziness/vela/ui/protocol/ssh"
)

func TestRemoteJoin(t *testing.T) {
	cases := []struct{ dir, name, want string }{
		{"/", "a.txt", "/a.txt"},
		{"", "a.txt", "/a.txt"},
		{"/home", "a.txt", "/home/a.txt"},
		{"/home/", "a.txt", "/home/a.txt"},
		{"/home/user", "dir", "/home/user/dir"},
	}
	for _, tc := range cases {
		if got := remoteJoin(tc.dir, tc.name); got != tc.want {
			t.Errorf("remoteJoin(%q,%q) = %q, want %q", tc.dir, tc.name, got, tc.want)
		}
	}
}

func TestRemoteParent(t *testing.T) {
	cases := []struct{ in, want string }{
		{"/", "/"},
		{"/home", "/"},
		{"/home/user", "/home"},
		{"/home/user/", "/home"},
		{"a/b", "/a"},
		{"", "/"},
	}
	for _, tc := range cases {
		if got := remoteParent(tc.in); got != tc.want {
			t.Errorf("remoteParent(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestValidRemoteName(t *testing.T) {
	for _, ok := range []string{"file.txt", "my dir", "a-b_c"} {
		if !validRemoteName(ok) {
			t.Errorf("validRemoteName(%q) = false, want true", ok)
		}
	}
	for _, bad := range []string{"", ".", "..", "a/b", `a\b`, "/abs"} {
		if validRemoteName(bad) {
			t.Errorf("validRemoteName(%q) = true, want false", bad)
		}
	}
}

func TestNaturalLess(t *testing.T) {
	in := []string{"file10.txt", "file2.txt", "File1.txt", "abc", "abd"}
	want := []string{"abc", "abd", "File1.txt", "file2.txt", "file10.txt"}
	out := append([]string(nil), in...)
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if naturalLess(out[j], out[i]) {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	for i := range want {
		if out[i] != want[i] {
			t.Fatalf("sorted = %v, want %v", out, want)
		}
	}
}

func TestParseModeInput(t *testing.T) {
	cases := []struct {
		in   string
		want uint32
		ok   bool
	}{
		{"755", 0o755, true},
		{"0755", 0o755, true},
		{"0o755", 0o755, true},
		{"rwxr-xr-x", 0o755, true},
		{"", 0, false},
		{"888", 0, false},
		{"../etc", 0, false},
	}
	for _, tc := range cases {
		got, ok := parseModeInput(tc.in)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Errorf("parseModeInput(%q) = %o,%v want %o,%v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestFormatModeBits(t *testing.T) {
	if got := formatModeBits(0o755); got != "755" {
		t.Fatalf("formatModeBits(755) = %q", got)
	}
	if got := formatModeBits(0o4755); got != "4755" {
		t.Fatalf("formatModeBits(4755) = %q", got)
	}
}

func TestTransferUpsertRemove(t *testing.T) {
	list := transferUpsert(nil, transfer.ProgressData{ID: "a", Transferred: 1})
	list = transferUpsert(list, transfer.ProgressData{ID: "b"})
	list = transferUpsert(list, transfer.ProgressData{ID: "a", Transferred: 5})
	if len(list) != 2 {
		t.Fatalf("len = %d, want 2", len(list))
	}
	if list[0].Transferred != 5 {
		t.Fatalf("upsert did not replace: %+v", list[0])
	}
	list = transferRemove(list, "a")
	if len(list) != 1 || list[0].ID != "b" {
		t.Fatalf("remove failed: %+v", list)
	}
}

func TestSFTPStateSelection(t *testing.T) {
	s := newSFTPState("k", "/tmp")
	s.RemoteDir = "/remote"
	s.RemoteEntries = []sftp.FileInfo{{Name: "a"}, {Name: "b", IsDir: true}}
	s.LocalEntries = []localfs.Entry{{Path: "/tmp/x"}}

	s.ToggleRemote("a")
	s.ToggleRemote("a")
	if len(s.RemoteSelected) != 0 {
		t.Fatal("toggle did not clear")
	}
	s.ToggleRemote("a")
	if len(s.RemoteSelected) != 1 {
		t.Fatalf("select = %d", len(s.RemoteSelected))
	}
	// Single-select: picking another row replaces the selection.
	s.ToggleRemote("b")
	if len(s.RemoteSelected) != 1 || !s.RemoteSelected["b"] {
		t.Fatalf("single select = %v", s.RemoteSelected)
	}
	paths := s.RemotePaths()
	if len(paths) != 1 || paths[0] != "/remote/b" {
		t.Fatalf("RemotePaths = %v", paths)
	}
	s.PruneRemoteSelection()
	s.RemoteEntries = s.RemoteEntries[:1]
	s.PruneRemoteSelection()
	if len(s.RemoteSelected) != 0 {
		t.Fatalf("prune = %d", len(s.RemoteSelected))
	}
	s.ClearRemoteSelection()
	if len(s.RemoteSelected) != 0 {
		t.Fatal("clear failed")
	}
}

func TestSFTPOwnerKey(t *testing.T) {
	c := &Controller{}
	if got := c.sftpOwnerKey(reconnectReq{bookmarkID: "bm-1"}); got != "bm-1" {
		t.Fatalf("bookmark owner = %q", got)
	}
	req := reconnectReq{draft: protocol.Draft{Payload: sshui.Payload{User: "u", Host: "h"}}}
	if got := c.sftpOwnerKey(req); got != "u@h:22" {
		t.Fatalf("default port owner = %q", got)
	}
	req.draft.Payload = sshui.Payload{User: "u", Host: "h", Port: 2222}
	if got := c.sftpOwnerKey(req); got != "u@h:2222" {
		t.Fatalf("port owner = %q", got)
	}
	if got := c.sftpOwnerKey(reconnectReq{}); got != "" {
		t.Fatalf("empty owner = %q", got)
	}
}

func TestHandleWindowEventSkipsWhenSFTPOpen(t *testing.T) {
	st := &State{
		ActiveTab: "t1",
		Tabs: []Tab{{
			ID: "t1", Kind: TabSession, SessID: "s1",
			Status: TabStatusConnected, SFTPOpen: true,
		}},
		SFTP: map[string]*SFTPState{},
	}
	c := &Controller{}
	// Must not panic or touch a terminal while dual-pane SFTP covers
	// the stage.
	c.HandleWindowEvent(&gui.Event{}, st)
}

func TestSFTPCoversStage(t *testing.T) {
	tab := &Tab{ID: "t1", Kind: TabSession, SessID: "s1", SFTPOpen: true}
	st := &State{SFTP: map[string]*SFTPState{"s1": {}}}
	if !SFTPCoversStage(st, tab) {
		t.Fatal("dual-pane SFTP should cover the stage")
	}
	st.SFTP["s1"].LocalCollapsed = true
	if SFTPCoversStage(st, tab) {
		t.Fatal("collapsed local pane should leave the stage uncovered")
	}
	tab.SFTPOpen = false
	if SFTPCoversStage(st, tab) {
		t.Fatal("closed SFTP should not cover the stage")
	}
}

// TestOpenSFTPFadesInOnFirstOpen guards the first-open fade: a freshly
// created panel must start transparent and run the tween. The state's
// constructor default is opaque, which made the first open pop in.
func TestOpenSFTPFadesInOnFirstOpen(t *testing.T) {
	st := &State{
		ActiveTab: "t1",
		Tabs: []Tab{{
			ID: "t1", Kind: TabSession, SessID: "s1",
			Status: TabStatusConnected, Protocol: termio.ProtocolSSH,
		}},
		SFTP: map[string]*SFTPState{},
	}
	w := newTestWindow(t, st)
	c := &Controller{logger: zap.NewNop()}
	c.SetWindow(w)

	c.OpenSFTP(w, "t1")

	s := st.SFTP["s1"]
	if s == nil {
		t.Fatal("sftp state not created")
	}
	if s.Fade != 0 {
		t.Fatalf("first open fade=%.2f, want 0 so the surface fades in", s.Fade)
	}
	if !w.HasAnimation(SFTPFadeAnimID("s1")) {
		t.Fatal("first open should start the fade tween")
	}
}

func TestSFTPSurfaceActiveDuringFade(t *testing.T) {
	st := &State{
		ActiveTab: "t1",
		Tabs:      []Tab{{ID: "t1", Kind: TabSession, SessID: "s1", SFTPOpen: false}},
		SFTP:      map[string]*SFTPState{"s1": {Fade: 0.4, LocalCollapsed: false}},
	}
	tab := st.TabByID("t1")
	if !SFTPSurfaceActive(st, tab) {
		t.Fatal("fade surface should stay mounted while Fade > 0")
	}
	if SFTPCoversStage(st, tab) {
		t.Fatal("close-fade must not block term focus via SFTPCoversStage")
	}
	st.SFTP["s1"].Fade = 0
	if SFTPSurfaceActive(st, tab) {
		t.Fatal("Fade 0 should unmount the surface")
	}
}

func TestSFTPToggleLocalPaneKeepsSession(t *testing.T) {
	st := &State{
		ActiveTab: "t1",
		Tabs: []Tab{{
			ID: "t1", Kind: TabSession, SessID: "s1", SFTPOpen: true,
			Status: TabStatusConnected, Protocol: termio.ProtocolSSH,
		}},
		SFTP: map[string]*SFTPState{"s1": {RemoteDir: "/srv"}},
	}
	w := newTestWindow(t, st)
	c := &Controller{logger: zap.NewNop()}
	c.SetWindow(w)
	// Collapsing fades the local pane out first, then flips the layout.
	c.SFTPToggleLocalPane(w, "s1")
	s := st.SFTP["s1"]
	if !s.LocalCollapsing || s.LocalCollapsed {
		t.Fatalf("collapse should wait for the fade: collapsing=%v collapsed=%v",
			s.LocalCollapsing, s.LocalCollapsed)
	}
	if !w.HasAnimation(SFTPLocalFadeAnimID("s1")) {
		t.Fatal("collapsing should start the local pane fade")
	}
	w.TestStep(layout.FadeDuration * 2)
	if s.LocalCollapsing || !s.LocalCollapsed || s.RemoteDir != "/srv" {
		t.Fatalf("collapse did not land after the fade: %+v", s)
	}
	if w.HasAnimation(SFTPLocalFadeAnimID("s1")) {
		t.Fatal("fade should be gone once the collapse landed")
	}
	if s.LocalFade != 1 {
		t.Fatalf("local fade=%.2f after collapse, want 1", s.LocalFade)
	}
	c.OpenSFTP(w, "t1")
	if !st.SFTP["s1"].LocalCollapsed || !st.Tabs[0].SFTPOpen {
		t.Fatal("reopen cleared collapsed layout")
	}
	// Expanding fades the local pane back in instead of popping it.
	c.SFTPToggleLocalPane(w, "s1")
	if st.SFTP["s1"].LocalCollapsed {
		t.Fatal("second toggle should expand")
	}
	if !w.HasAnimation(SFTPLocalFadeAnimID("s1")) {
		t.Fatal("expanding should start the local pane fade")
	}
	if st.SFTP["s1"].LocalFade != 0 {
		t.Fatalf("local fade=%.2f, want 0 so the pane fades in", st.SFTP["s1"].LocalFade)
	}
	w.TestStep(layout.FadeDuration * 2)
	if st.SFTP["s1"].LocalFade != 1 {
		t.Fatalf("local fade=%.2f after the expand fade, want 1", st.SFTP["s1"].LocalFade)
	}
	// A second click mid collapse-fade cancels it and fades back from the
	// opacity the pane already has, so cancelling does not blink.
	c.SFTPToggleLocalPane(w, "s1")
	if !st.SFTP["s1"].LocalCollapsing {
		t.Fatal("collapse should be pending after the next toggle")
	}
	w.TestStep(layout.FadeDuration / 2)
	mid := st.SFTP["s1"].LocalFade
	if mid <= 0 || mid >= 1 {
		t.Fatalf("mid fade local fade=%.2f, want a partial value", mid)
	}
	c.SFTPToggleLocalPane(w, "s1")
	if got := st.SFTP["s1"].LocalFade; got != mid {
		t.Fatalf("cancel jumped the opacity %.2f -> %.2f", mid, got)
	}
	if st.SFTP["s1"].LocalCollapsing || st.SFTP["s1"].LocalCollapsed {
		t.Fatal("cancel should keep the local pane expanded")
	}
	w.TestStep(layout.FadeDuration * 2)
	if st.SFTP["s1"].LocalCollapsed || st.SFTP["s1"].LocalFade != 1 {
		t.Fatalf("cancelled collapse landed: %+v", st.SFTP["s1"])
	}
	// Closing the panel mid fade still settles the collapse, and the
	// landing must not take focus back from wherever the close put it.
	c.SFTPToggleLocalPane(w, "s1")
	if !st.SFTP["s1"].LocalCollapsing {
		t.Fatal("collapse should be pending")
	}
	c.CloseSFTP(w, "t1")
	w.TestStep(layout.FadeDuration * 2)
	if !st.SFTP["s1"].LocalCollapsed {
		t.Fatal("close during the fade should still settle the collapse")
	}
	if st.Tabs[0].SFTPOpen {
		t.Fatal("panel should stay closed after the fade")
	}
	// A fade cut short by a close must not leave a frozen opacity behind:
	// the next toggle would otherwise jump from 1 to that value.
	c.OpenSFTP(w, "t1")
	c.SFTPToggleLocalPane(w, "s1")
	w.TestStep(layout.FadeDuration / 2)
	c.CloseSFTP(w, "t1")
	c.OpenSFTP(w, "t1")
	if got := st.SFTP["s1"].LocalFade; got != 1 {
		t.Fatalf("local fade=%.2f after reopening mid fade, want 1", got)
	}
}

func TestOnTerminalCwdGating(t *testing.T) {
	st := &State{
		ActiveTab: "t1",
		Tabs:      []Tab{{ID: "t1", Kind: TabSession, SessID: "s1", SFTPOpen: true}},
		SFTP: map[string]*SFTPState{
			"s1": {Status: SFTPReady, RemoteReady: true, RemoteDir: "/old"},
		},
	}
	w := newTestWindow(t, st)
	c := &Controller{logger: zap.NewNop()}
	c.SetWindow(w)
	// Panel closed for the tab: cwd follow is suppressed.
	st.Tabs[0].SFTPOpen = false
	c.OnTerminalCwd("s1", "/new")
	if s := st.SFTP["s1"]; s.RemoteDir != "/old" {
		t.Fatalf("cwd followed while panel closed: %q", s.RemoteDir)
	}
}

// TestLocalListDirMarksHomeListing guards the local pane's loading marker:
// an empty pane dir still lists home, so the resolved target must not be
// empty or the pane shows no loading overlay during that listing.
func TestLocalListDirMarksHomeListing(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skipf("no home dir: %v", err)
	}
	if got := localListDir("", ""); got != home {
		t.Fatalf("localListDir(empty, empty) = %q, want home %q", got, home)
	}
	if got := localListDir("/home/u", ""); got != "/home/u" {
		t.Fatalf("localListDir should keep the pane dir, got %q", got)
	}
	if got := localListDir("/home/u", "/tmp"); got != "/tmp" {
		t.Fatalf("localListDir should honor an explicit dir, got %q", got)
	}
}

// TestBeginPaneBusyRejectsOverlap guards the single-flight pane overlay: a
// second operation on a busy pane is refused, so its completion cannot
// clear the first operation's label, and panes stay independent.
func TestBeginPaneBusyRejectsOverlap(t *testing.T) {
	st := &State{SFTP: map[string]*SFTPState{
		"s1": {RemoteSelected: map[string]bool{}, LocalSelected: map[string]bool{}},
	}}
	w := newTestWindow(t, st)
	c := &Controller{logger: zap.NewNop()}
	c.SetWindow(w)

	if !c.beginPaneBusy(w, "s1", true, "delete") {
		t.Fatal("first claim should succeed")
	}
	if c.beginPaneBusy(w, "s1", true, "check") {
		t.Fatal("second claim on a busy pane should be refused")
	}
	if got := st.SFTP["s1"].RemoteBusy; got != "delete" {
		t.Fatalf("RemoteBusy = %q, want the first operation's label", got)
	}
	if !c.beginPaneBusy(w, "s1", false, "download") {
		t.Fatal("local pane claim should be independent of the remote pane")
	}
	c.clearPaneBusy(w, "s1", true)
	if st.SFTP["s1"].RemoteBusy != "" {
		t.Fatal("remote pane should be idle after clear")
	}
	if st.SFTP["s1"].LocalBusy != "download" {
		t.Fatal("clearing one pane must not touch the other")
	}
}
