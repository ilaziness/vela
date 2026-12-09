package app

import (
	"testing"

	"go.uber.org/zap"
)

func TestOpenBookmarkIDs(t *testing.T) {
	c := &Controller{
		logger:    zap.NewNop(),
		reconnect: map[string]reconnectReq{},
	}
	st := &State{
		Tabs: []Tab{
			{ID: "form", Kind: TabConnect},
			{
				ID: "t1", Kind: TabSession,
				Panes: []Pane{
					{BookmarkID: "b1", Status: TabStatusConnected},
					{BookmarkID: "b2", Status: TabStatusConnecting},
				},
			},
			{
				ID: "t2", Kind: TabSession,
				Panes: []Pane{
					{BookmarkID: "b1", Status: TabStatusConnected},
				},
			},
			{
				ID: "t3", Kind: TabSession,
				Panes: []Pane{
					{Status: TabStatusDisconnected},
				},
			},
		},
	}
	c.reconnect[paneKey("t3", 0)] = reconnectReq{bookmarkID: "b3"}

	got := c.OpenBookmarkIDs(st)
	if len(got) != 3 {
		t.Fatalf("open = %#v, want 3 ids", got)
	}
	for _, id := range []string{"b1", "b2", "b3"} {
		if _, ok := got[id]; !ok {
			t.Fatalf("missing %s in %#v", id, got)
		}
	}

	// Closing the only b3 tab clears reconnect → no longer open.
	st.Tabs = st.Tabs[:3]
	delete(c.reconnect, paneKey("t3", 0))
	got = c.OpenBookmarkIDs(st)
	if _, ok := got["b3"]; ok {
		t.Fatal("closed tab must not keep b3 open")
	}
	if len(got) != 2 {
		t.Fatalf("open after close = %#v, want b1+b2", got)
	}
}

func TestNodeClickArmDoubleClick(t *testing.T) {
	var arm NodeClickArm
	if arm.DoubleClick("b:1") {
		t.Fatal("first click must not be a double")
	}
	if !arm.DoubleClick("b:1") {
		t.Fatal("second click on same id should double")
	}
	if arm.DoubleClick("b:1") {
		t.Fatal("third click starts a new streak")
	}
	if arm.DoubleClick("b:2") {
		t.Fatal("different id must not double")
	}
}
