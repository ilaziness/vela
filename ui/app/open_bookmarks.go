package app

import "time"

const nodeClickInterval = 500 * time.Millisecond

// NodeClickArm detects a double-click on the same tree node id.
type NodeClickArm struct {
	lastID   string
	lastTime time.Time
}

// DoubleClick reports whether id is a second press within the interval.
func (a *NodeClickArm) DoubleClick(id string) bool {
	now := time.Now()
	hit := a.lastID == id && !a.lastTime.IsZero() && now.Sub(a.lastTime) <= nodeClickInterval
	if hit {
		a.lastID = ""
		a.lastTime = time.Time{}
		return true
	}
	a.lastID = id
	a.lastTime = now
	return false
}

// OpenBookmarkIDs returns bookmark ids that still have at least one open
// pane or reconnectable tab. One bookmark with many tabs yields one entry.
func (c *Controller) OpenBookmarkIDs(st *State) map[string]struct{} {
	out := map[string]struct{}{}
	for _, tab := range st.Tabs {
		if tab.Kind != TabSession {
			continue
		}
		for i, p := range tab.Panes {
			if p.BookmarkID != "" {
				out[p.BookmarkID] = struct{}{}
				continue
			}
			if req, ok := c.reconnect[paneKey(tab.ID, i)]; ok && req.bookmarkID != "" {
				out[req.bookmarkID] = struct{}{}
			}
		}
	}
	return out
}
