package commandui

import (
	"path/filepath"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"

	"github.com/ilaziness/vela/internal/command"
	"github.com/ilaziness/vela/internal/i18n"
)

func TestLibraryEditButtonGeometry(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)
	d := &Deps{}

	st := &State{
		all: map[string][]command.Info{
			"ww": {{Category: "ww", Name: "ls", Command: "ls", IsCustom: true}},
		},
		dataLoaded: true,
		selCat:     "ww",
		selName:    "ls",
		selCustom:  true,
	}

	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  360,
		Height: 480,
		State:  st,
		OnInit: func(w *gui.Window) {
			w.SetView(func(w *gui.Window) gui.View {
				s := gui.State[State](w)
				return libraryPanel(d, s)
			})
		},
	})
	png := filepath.Join(t.TempDir(), "cmd-library-edit.png")
	if err := soft.RenderToPNG(win, 2, png); err != nil {
		t.Fatal(err)
	}

	root := win.TestRender(nil)
	edit := mustFindLayout(t, win, root, "cmd-edit")
	add := mustFindLayout(t, win, root, "cmd-add")
	del := mustFindLayout(t, win, root, "cmd-delete")
	t.Logf("edit x=%.1f y=%.1f w=%.1f h=%.1f disabled=%v",
		edit.Shape.X, edit.Shape.Y, edit.Shape.Width, edit.Shape.Height, edit.Shape.Disabled)
	if edit.Shape.Width < 8 || edit.Shape.Height < 8 {
		t.Fatalf("cmd-edit too small: %+v", edit.Shape)
	}
	if edit.Shape.Disabled {
		t.Fatal("cmd-edit should be enabled when selCustom")
	}
	if add.Shape.Y != edit.Shape.Y || del.Shape.Y != edit.Shape.Y {
		t.Fatalf("buttons not on one row: add.y=%.1f edit.y=%.1f del.y=%.1f",
			add.Shape.Y, edit.Shape.Y, del.Shape.Y)
	}
}

func TestLibraryEditButtonDisabledWithoutSelection(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)
	d := &Deps{}
	st := &State{all: map[string][]command.Info{}, dataLoaded: true}

	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  360,
		Height: 480,
		State:  st,
		OnInit: func(w *gui.Window) {
			w.SetView(func(w *gui.Window) gui.View {
				return libraryPanel(d, gui.State[State](w))
			})
		},
	})
	if err := soft.RenderToPNG(win, 2, filepath.Join(t.TempDir(), "cmd-library-edit-off.png")); err != nil {
		t.Fatal(err)
	}
	root := win.TestRender(nil)
	edit := mustFindLayout(t, win, root, "cmd-edit")
	if !edit.Shape.Disabled {
		t.Fatal("cmd-edit should be disabled without custom selection")
	}
}

func mustFindLayout(t *testing.T, win *gui.Window, root *gui.Layout, leaf string) *gui.Layout {
	t.Helper()
	ids := win.ResolveID(leaf)
	if len(ids) == 0 {
		t.Fatalf("ResolveID(%q) empty", leaf)
	}
	for _, id := range ids {
		if ly, ok := root.FindByID(id); ok && ly.Shape != nil {
			return ly
		}
	}
	t.Fatalf("no layout for leaf %q (resolved %v)", leaf, ids)
	return nil
}

func TestCommandTreeNodesSortAndMarkCustom(t *testing.T) {
	all := map[string][]command.Info{
		"zebra": {},
		"alpha": {
			{Name: "zeta", Command: "z"},
			{Name: "beta", Command: "b", IsCustom: true},
		},
	}
	nodes := commandTreeNodes(all)
	if len(nodes) != 2 {
		t.Fatalf("categories = %d, want 2", len(nodes))
	}
	// "alpha" sorts before "zebra ".
	if nodes[0].ID != nodeCatPrefix+"alpha" {
		t.Fatalf("first category = %q", nodes[0].ID)
	}
	kids := nodes[0].Nodes
	if len(kids) != 2 || kids[0].Text != "beta *" || kids[1].Text != "zeta" {
		t.Fatalf("kids = %+v", kids)
	}
	if kids[0].Icon != gui.IconPencil || kids[1].Icon != gui.IconTerminal {
		t.Fatalf("icons = %q %q", kids[0].Icon, kids[1].Icon)
	}
	if kids[0].ID != nodeCmdPrefix+"alpha"+nodeCmdSep+"beta" {
		t.Fatalf("leaf id = %q", kids[0].ID)
	}
}

func TestSelectedIDs(t *testing.T) {
	st := &State{selectedSess: map[string]bool{"b": true, "a": true}}
	ids := st.selectedIDs()
	if len(ids) != 2 {
		t.Fatalf("ids = %v", ids)
	}
	st2 := &State{}
	st2.ensureLoaded()
	if len(st2.selectedIDs()) != 0 {
		t.Fatal("empty selection should yield no ids")
	}
}
