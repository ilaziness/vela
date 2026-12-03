package app

import (
	"errors"
	"testing"

	"github.com/ilaziness/vela/internal/bookmark"
	"github.com/ilaziness/vela/internal/termio"
	"github.com/ilaziness/vela/ui/protocol"
	"go.uber.org/zap"
)

func TestOpenConnectingBookmarkTabParallel(t *testing.T) {
	st := &State{
		ActiveTab: "t0",
		Tabs:      []Tab{{ID: "t0", Kind: TabConnect, Status: TabStatusIdle}},
		BookmarkGroups: []*bookmark.Group{{
			Name: "g",
			Bookmarks: []bookmark.Bookmark{
				{ID: "b1", Title: "alpha", User: "root", Protocol: "ssh"},
				{ID: "b2", Title: "beta", User: "ops", Protocol: "ssh"},
			},
		}},
	}
	w := newTestWindow(t, st)
	c := &Controller{logger: zap.NewNop(), dialGen: map[string]uint64{}, vaultWaiting: map[string]string{}}

	t1 := c.openConnectingBookmarkTab(w, "b1")
	t2 := c.openConnectingBookmarkTab(w, "b2")

	if st.Busy {
		t.Fatal("Busy should stay false for parallel bookmark dials")
	}
	if t1.tabID == t2.tabID {
		t.Fatal("expected distinct tabs")
	}
	tab1 := st.TabByID(t1.tabID)
	tab2 := st.TabByID(t2.tabID)
	if tab1 == nil || tab2 == nil {
		t.Fatal("missing connecting tabs")
	}
	for _, tab := range []*Tab{tab1, tab2} {
		if tab.Kind != TabSession {
			t.Fatalf("kind = %v, want session", tab.Kind)
		}
		tab.EnsurePanes()
		if tab.Panes[0].Status != TabStatusConnecting {
			t.Fatalf("status = %v, want connecting", tab.Panes[0].Status)
		}
	}
	if tab1.Panes[0].Label != "alpha@root" || tab1.Panes[0].BookmarkID != "b1" {
		t.Fatalf("tab1 pane = %+v", tab1.Panes[0])
	}
	if tab2.Panes[0].Label != "beta@ops" || tab2.Panes[0].BookmarkID != "b2" {
		t.Fatalf("tab2 pane = %+v", tab2.Panes[0])
	}
	if st.ActiveTab != t2.tabID {
		t.Fatalf("active = %q, want latest %q", st.ActiveTab, t2.tabID)
	}
}

func TestDialFailedRegistersReconnect(t *testing.T) {
	st := &State{
		ActiveTab: "t1",
		Tabs: []Tab{{
			ID: "t1", Kind: TabSession, Status: TabStatusConnecting,
			Panes: []Pane{{Status: TabStatusConnecting, BookmarkID: "b1", Label: "box@root"}},
		}},
	}
	w := newTestWindow(t, st)
	c := &Controller{logger: zap.NewNop(), reconnect: map[string]reconnectReq{}}

	req := reconnectReq{bookmarkID: "b1", label: "box@root"}
	c.dialFailed(w, paneRef{tabID: "t1", pane: 0}, errors.New("refused"), req)

	tab := st.TabByID("t1")
	if tab.Panes[0].Status != TabStatusDisconnected {
		t.Fatalf("status = %v, want disconnected", tab.Panes[0].Status)
	}
	if tab.Panes[0].ConnErr != "refused" {
		t.Fatalf("ConnErr = %q", tab.Panes[0].ConnErr)
	}
	got, ok := c.reconnect[paneKey("t1", 0)]
	if !ok || got.bookmarkID != "b1" {
		t.Fatalf("reconnect = %+v ok=%v", got, ok)
	}
}

func TestDialFailedFormStaysForm(t *testing.T) {
	st := &State{
		ActiveTab: "t1",
		Tabs:      []Tab{{ID: "t1", Kind: TabConnect, Status: TabStatusConnecting, Draft: protocol.Draft{Protocol: termio.ProtocolSSH}}},
	}
	w := newTestWindow(t, st)
	c := &Controller{logger: zap.NewNop(), reconnect: map[string]reconnectReq{}}

	req := reconnectReq{draft: protocol.Draft{Protocol: termio.ProtocolSSH}}
	c.dialFailed(w, paneRef{tabID: "t1", pane: -1}, errors.New("no route"), req)

	tab := st.TabByID("t1")
	if tab.Kind != TabConnect || tab.Status != TabStatusIdle {
		t.Fatalf("kind=%v status=%v, want idle connect form", tab.Kind, tab.Status)
	}
	if tab.Draft.Protocol != termio.ProtocolSSH {
		t.Fatal("form draft must be kept for retry")
	}
	if _, ok := c.reconnect[paneKey("t1", 0)]; ok {
		t.Fatal("form failure must not register reconnect")
	}
}

func TestCancelDialInvalidatesCompletion(t *testing.T) {
	c := &Controller{dialGen: map[string]uint64{}, reconnect: map[string]reconnectReq{}}
	key := paneKey("t1", 0)
	gen := c.beginDial(key)
	c.cancelDial(key)
	if c.dialMatches(key, gen) {
		t.Fatal("cancelled dial should not match")
	}
}

func TestCloseConnectingPaneCancelsDial(t *testing.T) {
	st := &State{
		ActiveTab: "t1",
		Tabs: []Tab{{
			ID: "t1", Kind: TabSession,
			Panes: []Pane{{Status: TabStatusConnecting, BookmarkID: "b1"}},
		}},
	}
	w := newTestWindow(t, st)
	c := &Controller{logger: zap.NewNop(), dialGen: map[string]uint64{}, reconnect: map[string]reconnectReq{}}
	key := paneKey("t1", 0)
	gen := c.beginDial(key)

	c.ClosePane(w, "t1", 0)

	if c.dialMatches(key, gen) {
		t.Fatal("close should invalidate dial gen")
	}
	tab := st.TabByID("t1")
	if tab.Panes[0].Status != TabStatusIdle {
		t.Fatalf("status = %v, want idle", tab.Panes[0].Status)
	}
}

func TestParsePaneKey(t *testing.T) {
	tabID, pane, ok := parsePaneKey("tab-sess-3#1")
	if !ok || tabID != "tab-sess-3" || pane != 1 {
		t.Fatalf("got %q %d %v", tabID, pane, ok)
	}
	if dialKey(paneRef{tabID: "t", pane: -1}) != "t#0" {
		t.Fatal("form-style target should normalize to pane 0")
	}
}

func TestSlotBusyIncludesConnecting(t *testing.T) {
	if !slotBusy(Pane{Status: TabStatusConnecting}) {
		t.Fatal("Connecting pane must be preserved across layout changes")
	}
}

func TestCloseConnectFormCancelsDial(t *testing.T) {
	st := &State{
		ActiveTab: "t1",
		Tabs:      []Tab{{ID: "t1", Kind: TabConnect, Status: TabStatusConnecting}},
	}
	w := newTestWindow(t, st)
	c := &Controller{logger: zap.NewNop(), dialGen: map[string]uint64{}, reconnect: map[string]reconnectReq{}}
	key := paneKey("t1", 0)
	gen := c.beginDial(key)

	c.closeTabNow(w, "t1")

	if c.dialMatches(key, gen) {
		t.Fatal("closing a connecting form must invalidate dial gen")
	}
}

func TestResolvePaneTargetGoneDoesNotResurrect(t *testing.T) {
	st := &State{ActiveTab: "", Tabs: nil}
	c := &Controller{}
	_, _, err := c.resolvePaneTarget(st, paneRef{tabID: "missing", pane: -1})
	if err == nil {
		t.Fatal("expected target_gone for closed form tab")
	}
	if len(st.Tabs) != 0 {
		t.Fatalf("must not create a replacement tab, got %d", len(st.Tabs))
	}
}
