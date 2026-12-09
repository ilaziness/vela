package bookmarks

import (
	"path/filepath"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"

	"github.com/ilaziness/vela/internal/bookmark"
)

func TestBookmarkTreeTextStyle(t *testing.T) {
	def := gui.CurrentTheme().TextStyleDef
	wantNamed, ok := parseBookmarkColor("red")
	if !ok {
		t.Fatal("named red should parse")
	}
	wantHex, ok := parseBookmarkColor("#336699")
	if !ok {
		t.Fatal("hex should parse")
	}

	named := bookmarkTreeTextStyle(bookmark.Bookmark{Color: "red"})
	if named.Color != wantNamed {
		t.Fatalf("named color = %s, want %s", named.Color.Hex(), wantNamed.Hex())
	}
	if named.Size != def.Size || named.Family != def.Family {
		t.Fatalf("named style drifted: size %.1f family %q", named.Size, named.Family)
	}

	hex := bookmarkTreeTextStyle(bookmark.Bookmark{Color: "#336699"})
	if hex.Color != wantHex {
		t.Fatalf("hex color = %s, want %s", hex.Color.Hex(), wantHex.Hex())
	}
	if bookmarkTreeTextStyle(bookmark.Bookmark{}) != (gui.TextStyle{}) {
		t.Fatal("empty color should keep zero style")
	}
	if bookmarkTreeTextStyle(bookmark.Bookmark{Color: "magenta"}) != (gui.TextStyle{}) {
		t.Fatal("bad color should keep zero style")
	}
}

func TestBookmarkTreeTextUsesColor(t *testing.T) {
	groups := []*bookmark.Group{{
		Name: "lab",
		Bookmarks: []bookmark.Bookmark{
			{ID: "1", Title: "Red Host", User: "root", Host: "10.0.0.1", Color: "red"},
			{ID: "2", Title: "Plain Host", User: "root", Host: "10.0.0.2"},
			{ID: "3", Title: "Hex Host", User: "root", Host: "10.0.0.3", Color: "#336699"},
		},
	}}
	redText := treeBookmarkText(groups[0].Bookmarks[0])
	plainText := treeBookmarkText(groups[0].Bookmarks[1])
	hexText := treeBookmarkText(groups[0].Bookmarks[2])
	wantRed, _ := parseBookmarkColor("red")
	wantHex, _ := parseBookmarkColor("#336699")
	defColor := gui.CurrentTheme().TextStyleDef.Color

	check := func(t *testing.T, root *gui.Layout) {
		t.Helper()
		red := findText(root, redText)
		plain := findText(root, plainText)
		hex := findText(root, hexText)
		if red == nil || plain == nil || hex == nil {
			t.Fatalf("missing row text red=%v plain=%v hex=%v", red != nil, plain != nil, hex != nil)
		}
		assertTextColor(t, red, wantRed)
		assertTextColor(t, plain, defColor)
		assertTextColor(t, hex, wantHex)
		if red.Shape.Height != plain.Shape.Height || hex.Shape.Height != plain.Shape.Height {
			t.Fatalf("row text height drifted: red %.1f plain %.1f hex %.1f",
				red.Shape.Height, plain.Shape.Height, hex.Shape.Height)
		}
	}

	t.Run("quick-connect", func(t *testing.T) {
		expanded := map[string]bool{}
		w := gui.NewTestWindow(t, gui.WindowCfg{Width: 320, Height: 280})
		root := w.TestRender(func(win *gui.Window) gui.View {
			return ConnectTree(ConnectTreeCfg{
				Groups:   groups,
				Expanded: expanded,
			})
		})
		expandGroup(t, w, root, "lab")
		root = w.TestRender(nil)
		check(t, root)
	})

	t.Run("manager", func(t *testing.T) {
		w := gui.NewTestWindow(t, gui.WindowCfg{
			Width: 320, Height: 280,
			State: &State{Groups: groups, TreeExpanded: map[string]bool{}},
		})
		root := w.TestRender(func(win *gui.Window) gui.View {
			return bookmarkTree(win, nil)
		})
		expandGroup(t, w, root, "lab")
		root = w.TestRender(nil)
		check(t, root)
	})
}

func TestConnectTreeOpenDot(t *testing.T) {
	groups := []*bookmark.Group{{
		Name: "lab",
		Bookmarks: []bookmark.Bookmark{
			{ID: "open-1", Title: "Live", User: "root", Host: "10.0.0.1"},
			{ID: "idle-2", Title: "Idle", User: "root", Host: "10.0.0.2"},
		},
	}}
	expanded := map[string]bool{"g:lab": true}
	open := map[string]struct{}{"open-1": {}}

	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 320, Height: 280})
	root := w.TestRender(func(win *gui.Window) gui.View {
		return ConnectTree(ConnectTreeCfg{
			Groups:   groups,
			Expanded: expanded,
			OpenIDs:  open,
		})
	})

	dotIDs := w.ResolveID("qc-tree-dot-open-1")
	if len(dotIDs) == 0 {
		t.Fatal("missing open-dot for open-1")
	}
	var dot *gui.Layout
	for _, id := range dotIDs {
		if ly, ok := root.FindByID(id); ok {
			dot = ly
			break
		}
	}
	if dot == nil || dot.Shape == nil {
		t.Fatal("open-dot layout missing")
	}
	if dot.Shape.Width < bmTreeDotSize-0.5 || dot.Shape.Height < bmTreeDotSize-0.5 {
		t.Fatalf("dot size = %.1fx%.1f, want ~%.0f", dot.Shape.Width, dot.Shape.Height, bmTreeDotSize)
	}
	want := gui.CurrentTheme().TextStyleSuccess.Color
	if got := dot.Shape.Color; got.R != want.R || got.G != want.G || got.B != want.B {
		t.Fatalf("dot color = %s, want %s", got.Hex(), want.Hex())
	}

	live := findText(root, treeBookmarkText(groups[0].Bookmarks[0]))
	if live == nil || live.Shape == nil {
		t.Fatal("live bookmark label missing")
	}
	if dot.Shape.X+dot.Shape.Width > live.Shape.X+0.5 {
		t.Fatalf("dot should sit before label: dot.x+w=%.1f label.x=%.1f",
			dot.Shape.X+dot.Shape.Width, live.Shape.X)
	}
	if len(w.ResolveID("qc-tree-dot-idle-2")) != 0 {
		t.Fatal("idle bookmark must not show a dot")
	}
}

func TestBookmarkTreeRowMetrics(t *testing.T) {
	groups := []*bookmark.Group{{
		Name: "lab",
		Bookmarks: []bookmark.Bookmark{
			{ID: "1", Title: "本地", User: "test", Host: "127.0.0.1", Icon: "os:windows-10"},
		},
	}}
	expanded := map[string]bool{"g:lab": true}
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 280, Height: 160})
	root := w.TestRender(func(win *gui.Window) gui.View {
		return ConnectTree(ConnectTreeCfg{Groups: groups, Expanded: expanded})
	})
	rowIDs := w.ResolveID("qc-tree-row-b:1")
	if len(rowIDs) == 0 {
		t.Fatal("missing bookmark row")
	}
	row, ok := root.FindByID(rowIDs[0])
	if !ok || row.Shape == nil {
		t.Fatal("row layout missing")
	}
	label := findText(root, treeBookmarkText(groups[0].Bookmarks[0]))
	if label == nil || label.Shape == nil {
		t.Fatal("label missing")
	}
	wantY := row.Shape.Y + bmTreeRowPadV + bmTreeLabelNudge
	if label.Shape.Y < wantY-0.5 {
		t.Fatalf("label y=%.1f, want >= %.1f (row y=%.1f)", label.Shape.Y, wantY, row.Shape.Y)
	}
	png := filepath.Join(t.TempDir(), "tree-row.png")
	if err := soft.RenderToPNG(w, 2, png); err != nil {
		t.Fatal(err)
	}
}

func TestConnectTreeDoubleClickActivates(t *testing.T) {
	groups := []*bookmark.Group{{
		Name: "lab",
		Bookmarks: []bookmark.Bookmark{
			{ID: "b1", Title: "Box", User: "root", Host: "10.0.0.1"},
		},
	}}
	expanded := map[string]bool{"g:lab": true}
	var selected string
	var activated string
	// Alternating double-click: 2nd click on same id activates.
	clicks := map[string]int{}

	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 320, Height: 280})
	root := w.TestRender(func(win *gui.Window) gui.View {
		return ConnectTree(ConnectTreeCfg{
			Groups:   groups,
			Expanded: expanded,
			IsDoubleClick: func(nodeID string) bool {
				clicks[nodeID]++
				return clicks[nodeID]%2 == 0
			},
			OnSelect: func(nodeID string) {
				selected = nodeID
			},
			OnActivate: func(id string) {
				activated = id
			},
		})
	})
	label := findText(root, treeBookmarkText(groups[0].Bookmarks[0]))
	if label == nil || label.Shape == nil {
		t.Fatal("bookmark label missing")
	}
	click := func() {
		w.EventFn(&gui.Event{
			Type: gui.EventMouseDown, MouseButton: gui.MouseLeft,
			MouseX: label.Shape.X + label.Shape.Width/2,
			MouseY: label.Shape.Y + label.Shape.Height/2,
		})
	}
	click()
	if selected != "b:b1" {
		t.Fatalf("single click selected = %q, want b:b1", selected)
	}
	if activated != "" {
		t.Fatalf("single click must not activate, got %q", activated)
	}
	click()
	if activated != "b1" {
		t.Fatalf("double click activated = %q, want b1", activated)
	}
}

func expandGroup(t *testing.T, w *gui.Window, root *gui.Layout, name string) {
	t.Helper()
	ly := findText(root, name)
	if ly == nil || ly.Shape == nil {
		t.Fatalf("group %q not in tree", name)
	}
	w.EventFn(&gui.Event{
		Type: gui.EventMouseDown, MouseButton: gui.MouseLeft,
		MouseX: ly.Shape.X + ly.Shape.Width/2,
		MouseY: ly.Shape.Y + ly.Shape.Height/2,
	})
}

func findText(ly *gui.Layout, text string) *gui.Layout {
	if ly == nil {
		return nil
	}
	if ly.Shape != nil && ly.Shape.TC != nil && ly.Shape.TC.Text == text {
		return ly
	}
	for i := range ly.Children {
		if hit := findText(&ly.Children[i], text); hit != nil {
			return hit
		}
	}
	return nil
}

func assertTextColor(t *testing.T, ly *gui.Layout, want gui.Color) {
	t.Helper()
	if ly.Shape == nil || ly.Shape.TC == nil || ly.Shape.TC.TextStyle == nil {
		t.Fatal("text style missing")
	}
	got := ly.Shape.TC.TextStyle.Color
	if got.R != want.R || got.G != want.G || got.B != want.B || got.A != want.A {
		t.Fatalf("text %q color = %s, want %s", ly.Shape.TC.Text, got.Hex(), want.Hex())
	}
}
