package bookmarks

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"

	"github.com/ilaziness/vela/internal/bookmark"
	"github.com/ilaziness/vela/internal/i18n"
)

// editorFadeShape resolves a leaf and returns its laid-out shape.
func editorFadeShape(t *testing.T, win *gui.Window, root *gui.Layout, leaf string) *gui.Shape {
	t.Helper()
	for _, id := range win.ResolveID(leaf) {
		if ly, ok := root.FindByID(id); ok && ly.Shape != nil {
			return ly.Shape
		}
	}
	t.Fatalf("no layout for leaf %q", leaf)
	return nil
}

// TestEditorTabSwitchFadesBody guards the category tab fade: the tab
// bar stays opaque while the switched-in section body fades in.
func TestEditorTabSwitchFadesBody(t *testing.T) {
	i18n.SetLanguage("en")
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

	_ = win.TestRender(nil)
	// The first paint fades in too; settle it before measuring a switch.
	win.TestStep(400 * time.Millisecond)
	root := win.TestRender(nil)
	if op := editorFadeShape(t, win, root, "bm-title").Opacity; op < 0.999 {
		t.Fatalf("resting body opacity=%.2f, want 1", op)
	}

	win.TestStep(0)
	if err := win.TestClick(gui.ScopeID("bm-tabs", "tab", tabConnection)); err != nil {
		t.Fatal(err)
	}
	root = win.TestRender(nil)
	if op := editorFadeShape(t, win, root, "bm-host").Opacity; op > 0.01 {
		t.Fatalf("switched-in body opacity=%.2f, want ~0", op)
	}
	if op := editorFadeShape(t, win, root, "bm-tabs").Opacity; op < 0.999 {
		t.Fatalf("tab bar opacity=%.2f, want 1 (only the body fades)", op)
	}

	win.TestStep(140 * time.Millisecond)
	root = win.TestRender(nil)
	if op := editorFadeShape(t, win, root, "bm-host").Opacity; op <= 0 || op >= 1 {
		t.Fatalf("mid-fade body opacity=%.2f, want between 0 and 1", op)
	}

	win.TestStep(400 * time.Millisecond)
	root = win.TestRender(nil)
	if op := editorFadeShape(t, win, root, "bm-host").Opacity; op < 0.999 {
		t.Fatalf("settled body opacity=%.2f, want 1", op)
	}
}

// TestEditorSelectionFadesPane guards the right-pane fade: picking
// another bookmark starts the draft pane transparent and settles at full
// opacity without moving it.
func TestEditorSelectionFadesPane(t *testing.T) {
	i18n.SetLanguage("en")
	st := &State{loaded: true}
	loadDraftFromBookmark(st, bookmark.Bookmark{
		ID: "b1", Title: "web-1", Protocol: "ssh", Port: 22, Host: "10.0.0.1", User: "root",
	})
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

	_ = win.TestRender(nil)
	win.TestStep(400 * time.Millisecond)
	root := win.TestRender(nil)
	start := editorFadeShape(t, win, root, "bm-title")
	if start.Opacity < 0.999 {
		t.Fatalf("resting pane opacity=%.2f, want 1", start.Opacity)
	}
	startShape := *start

	win.TestStep(0)
	loadDraftFromBookmark(st, bookmark.Bookmark{
		ID: "b2", Title: "web-2", Protocol: "ssh", Port: 22, Host: "10.0.0.2", User: "root",
	})
	root = win.TestRender(nil)
	pane := editorFadeShape(t, win, root, "bm-title")
	if pane.Opacity > 0.01 {
		t.Fatalf("switched-in pane opacity=%.2f, want ~0", pane.Opacity)
	}

	win.TestStep(140 * time.Millisecond)
	root = win.TestRender(nil)
	pane = editorFadeShape(t, win, root, "bm-title")
	if pane.Opacity <= 0 || pane.Opacity >= 1 {
		t.Fatalf("mid-fade pane opacity=%.2f, want between 0 and 1", pane.Opacity)
	}
	// The fade is opacity only: the wrapper must not move the content.
	if pane.X != startShape.X || pane.Y != startShape.Y ||
		pane.Width != startShape.Width || pane.Height != startShape.Height {
		t.Fatalf("fade moved the pane: start=%.1f,%.1f %.1fx%.1f mid=%.1f,%.1f %.1fx%.1f",
			startShape.X, startShape.Y, startShape.Width, startShape.Height,
			pane.X, pane.Y, pane.Width, pane.Height)
	}

	win.TestStep(400 * time.Millisecond)
	root = win.TestRender(nil)
	settled := editorFadeShape(t, win, root, "bm-title")
	if settled.Opacity < 0.999 {
		t.Fatalf("settled pane opacity=%.2f, want 1", settled.Opacity)
	}

	// Preview for local inspection only (AGENTS §6).
	png := filepath.Join(t.TempDir(), "bookmarks-editor-fade.png")
	if err := soft.RenderToPNG(win, 2, png); err != nil {
		t.Fatal(err)
	}
}

// TestSelectionChangeKeepsSingleFade guards that picking another bookmark
// while a category tab is open does not stack the pane fade and the tab
// fade: the selection resets the tab to basic in the same frame, and two
// multiplied opacities would make the body dimmer than the pane around
// it mid-transition.
func TestSelectionChangeKeepsSingleFade(t *testing.T) {
	i18n.SetLanguage("en")
	st := &State{loaded: true}
	loadDraftFromBookmark(st, bookmark.Bookmark{
		ID: "b1", Title: "web-1", Protocol: "ssh", Port: 22, Host: "10.0.0.1", User: "root",
	})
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

	_ = win.TestRender(nil)
	win.TestStep(400 * time.Millisecond)
	_ = win.TestRender(nil)
	if err := win.TestClick(gui.ScopeID("bm-tabs", "tab", tabAuth)); err != nil {
		t.Fatal(err)
	}
	win.TestStep(400 * time.Millisecond)
	_ = win.TestRender(nil)

	win.TestStep(0)
	loadDraftFromBookmark(st, bookmark.Bookmark{
		ID: "b2", Title: "web-2", Protocol: "ssh", Port: 22, Host: "10.0.0.2", User: "root",
	})
	root := win.TestRender(nil)
	if win.HasAnimation(editorTabFadeAnimID) {
		t.Fatal("selection change stacked the tab fade on the pane fade")
	}
	if op := editorFadeShape(t, win, root, "bm-title").Opacity; op > 0.01 {
		t.Fatalf("switched-in pane opacity=%.2f, want ~0", op)
	}

	win.TestStep(140 * time.Millisecond)
	root = win.TestRender(nil)
	op := editorFadeShape(t, win, root, "bm-title").Opacity
	t.Logf("mid-fade body opacity=%.2f", op)
	if op <= 0.2 || op >= 1 {
		t.Fatalf("mid-fade body opacity=%.2f, want the single pane fade (~0.33)", op)
	}
}
