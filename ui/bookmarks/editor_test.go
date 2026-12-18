package bookmarks

import (
	"path/filepath"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"

	"github.com/ilaziness/vela/internal/bookmark"
	"github.com/ilaziness/vela/internal/i18n"
)

// TestEditorTabsSwitchBody 校验书签编辑器用 TabBar 切换分类：
// 点击切 tab 后主体字段替换，serial 协议隐藏认证/会话并回退到连接信息。
func TestEditorTabsSwitchBody(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)
	st := &State{
		Editing:   true,
		ActiveTab: tabBasic,
		loaded:    true,
		Draft: bookmark.Bookmark{
			Title: "web-1", Protocol: "ssh", Port: 22, Host: "10.0.0.1", User: "root",
		},
	}
	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  860,
		Height: 600,
		State:  st,
		OnInit: func(w *gui.Window) {
			w.SetView(func(w *gui.Window) gui.View {
				return editor(w, &Deps{})
			})
		},
	})
	png := filepath.Join(t.TempDir(), "bookmarks-editor.png")
	if err := soft.RenderToPNG(win, 2, png); err != nil {
		t.Fatal(err)
	}

	root := win.TestRender(nil)
	assertEditorTabsOnOneRow(t, win, root, []string{tabBasic, tabConnection, tabAuth, tabSession})

	if err := win.TestClick(gui.ScopeID("bm-tabs", "tab", tabConnection)); err != nil {
		t.Fatal(err)
	}
	if st.ActiveTab != tabConnection {
		t.Fatalf("ActiveTab = %q, want %q", st.ActiveTab, tabConnection)
	}
	root = win.TestRender(nil)
	mustFindLeaf(t, win, root, "bm-host")
	if ids := win.ResolveID("bm-title"); len(ids) != 0 {
		t.Fatal("basic body should be gone after switching to connection")
	}

	if err := win.TestClick(gui.ScopeID("bm-tabs", "tab", tabBasic)); err != nil {
		t.Fatal(err)
	}
	if st.ActiveTab != tabBasic {
		t.Fatalf("ActiveTab = %q, want %q", st.ActiveTab, tabBasic)
	}
	root = win.TestRender(nil)
	mustFindLeaf(t, win, root, "bm-title")

	// serial 协议只有基本信息/连接信息两个 tab；停留在认证页时回退到连接信息。
	st.Draft.Protocol = "serial"
	st.ActiveTab = tabAuth
	root = win.TestRender(nil)
	if st.ActiveTab != tabConnection {
		t.Fatalf("serial ActiveTab = %q, want %q", st.ActiveTab, tabConnection)
	}
	assertEditorTabsOnOneRow(t, win, root, []string{tabBasic, tabConnection})
	for _, hidden := range []string{tabAuth, tabSession} {
		if ids := win.ResolveID(gui.ScopeID("bm-tabs", "tab", hidden)); len(ids) != 0 {
			t.Fatalf("tab %s should be hidden for serial", hidden)
		}
	}
}

// assertEditorTabsOnOneRow 校验 tab 从左到右同排，且位于内容上方。
func assertEditorTabsOnOneRow(t *testing.T, win *gui.Window, root *gui.Layout, tabs []string) {
	t.Helper()
	barIDs := win.ResolveID("bm-tabs")
	if len(barIDs) == 0 {
		t.Fatal("missing bookmark tab bar")
	}
	bar, ok := root.FindByID(barIDs[0])
	if !ok {
		t.Fatalf("bookmark tab bar %s not laid out", barIDs[0])
	}
	prevX := bar.Shape.X - 1
	for _, tab := range tabs {
		ids := win.ResolveID(gui.ScopeID("bm-tabs", "tab", tab))
		if len(ids) == 0 {
			t.Fatalf("missing tab %s", tab)
		}
		ly, ok := root.FindByID(ids[0])
		if !ok {
			t.Fatalf("tab %s not laid out", tab)
		}
		if ly.Shape.Y != bar.Shape.Y {
			t.Fatalf("tab %s Y=%.1f, want bar row Y=%.1f", tab, ly.Shape.Y, bar.Shape.Y)
		}
		if ly.Shape.X <= prevX {
			t.Fatalf("tab %s X=%.1f should follow previous X=%.1f", tab, ly.Shape.X, prevX)
		}
		prevX = ly.Shape.X
	}
}

func mustFindLeaf(t *testing.T, win *gui.Window, root *gui.Layout, leaf string) {
	t.Helper()
	for _, id := range win.ResolveID(leaf) {
		if _, ok := root.FindByID(id); ok {
			return
		}
	}
	t.Fatalf("no layout for leaf %q", leaf)
}
