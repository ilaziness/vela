package shell_test

import (
	"testing"
	"time"

	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/internal/bookmark"
	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/ui/app"
	"github.com/ilaziness/vela/ui/shell"
)

// TestQuickConnectTreeFillsPanel guards the quick-connect dock layout:
// the bookmark tree owns the panel's remaining height, so its horizontal
// scrollbar rides the container's bottom edge instead of floating in the
// middle of the panel.
//
// The panel and its trailing divider are siblings, so they must be laid
// out in a Row. Stacking them in a Column split the dock height between
// the two Fill children and left the tree ending mid-panel.
func TestQuickConnectTreeFillsPanel(t *testing.T) {
	i18n.SetLanguage("zh-CN")
	st := &app.State{
		BookmarkGroups: []*bookmark.Group{
			{Name: "ssc", Bookmarks: []bookmark.Bookmark{
				{ID: "b1", Title: "dev — ss-dever@192.168.82.151:6122", Protocol: "ssh", Host: "192.168.82.151"},
				{ID: "b2", Title: "ubuntu — ubuntu@192.168.82.151:6122", Protocol: "ssh", Host: "192.168.82.151"},
				{ID: "b3", Title: "ubuntu 复制 — ubuntu@192.168.82.151:6122", Protocol: "ssh", Host: "192.168.82.151"},
			}},
			{Name: "易卡", Bookmarks: []bookmark.Bookmark{
				{ID: "b4", Title: "新书签 1 — test@127.0.0.1", Protocol: "ssh", Host: "127.0.0.1"},
			}},
			{Name: "希望城", Bookmarks: []bookmark.Bookmark{
				{ID: "b5", Title: "b2b跳板机 — dever@116.62.1.1", Protocol: "ssh", Host: "116.62.1.1"},
				{ID: "b6", Title: "b2b — root@172.23.0.13", Protocol: "ssh", Host: "172.23.0.13"},
			}},
			{Name: "默认", Bookmarks: []bookmark.Bookmark{
				{ID: "b7", Title: "本地 — test@127.0.0.1", Protocol: "ssh", Host: "127.0.0.1"},
			}},
		},
		ConnectTreeExpanded: map[string]bool{"g:ssc": true, "g:易卡": true, "g:希望城": true},
	}
	w := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  1000,
		Height: 700,
		State:  st,
	})
	view := func(win *gui.Window) gui.View {
		return shell.Root(win, &app.Controller{}, shell.Chrome{})
	}

	_ = w.TestRender(view)
	st.SideVisible = true
	st.ActiveNav = "quick-connect"
	root := settleSidebarOpenEdge(t, w, 400*time.Millisecond)

	dock := mustShape(t, w, root, "quick-connect-sidebar")
	panel := mustShape(t, w, root, "side-panel")
	treeLy, ok := findID(root, "qc-tree")
	if !ok {
		t.Fatal("qc-tree missing")
	}
	tree := treeLy.Shape

	// 1. The panel fills the dock height. A Column split it with the
	//    trailing divider, leaving it at half the dock.
	if got, want := panel.Height, dock.Height-2; absDiff(got, want) > geomEps {
		t.Fatalf("side-panel height=%.1f want %.1f (dock %.1f); the panel must fill the dock",
			got, want, dock.Height)
	}
	// 2. The tree is the last Fill child: its bottom edge lands on the
	//    panel's bottom padding.
	if got, want := tree.Y+tree.Height, panel.Y+panel.Height-10; absDiff(got, want) > geomEps {
		t.Fatalf("tree bottom=%.1f want %.1f (tree must fill the panel height)", got, want)
	}

	// 3. Both bars ride the tree's edges. Scrollbars carry no ID unless
	//    they use a look hook, so they are picked out of the tree's own
	//    children by shape.
	hbar := scrollbarIn(t, treeLy, true)
	if got, want := hbar.Y+hbar.Height, tree.Y+tree.Height; absDiff(got, want) > 4 {
		t.Fatalf("horizontal scrollbar bottom=%.1f want ~%.1f (tree bottom); it floats mid-panel",
			got, want)
	}
	vbar := scrollbarIn(t, treeLy, false)
	if absDiff(vbar.Height, tree.Height) > 4 {
		t.Fatalf("vertical scrollbar height=%.1f want ~%.1f (tree height)", vbar.Height, tree.Height)
	}
}

// scrollbarIn returns the overlaid scrollbar shape among a scrollable's
// direct children. horizontal picks the wide, short bar.
func scrollbarIn(t *testing.T, ly *gui.Layout, horizontal bool) *gui.Shape {
	t.Helper()
	if ly == nil {
		t.Fatal("scrollable layout missing")
	}
	for i := range ly.Children {
		c := ly.Children[i].Shape
		if c == nil || !c.OverDraw {
			continue
		}
		if horizontal == (c.Width > c.Height) {
			return c
		}
	}
	kind := "vertical"
	if horizontal {
		kind = "horizontal"
	}
	t.Fatalf("no %s scrollbar under %q", kind, ly.Shape.ID)
	return nil
}
