package bookmarks

import (
	"path/filepath"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/ui/layout"
)

func TestIconPickerCancelButton(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)
	w := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  640,
		Height: 520,
		State:  &State{},
		OnInit: func(win *gui.Window) {
			win.SetView(func(*gui.Window) gui.View {
				return gui.Column(layout.Flush(gui.ContainerCfg{Sizing: gui.FillFill}))
			})
			openIconPicker(win)
		},
	})
	png := filepath.Join(t.TempDir(), "icon-picker.png")
	if err := soft.RenderToPNG(w, 2, png); err != nil {
		t.Fatal(err)
	}
	root := w.TestRender(nil)
	scroll := mustFindLayout(t, w, root, "bm-iconpick-scroll")
	cancel := mustFindLayout(t, w, root, "bm-iconpick-cancel")
	first := mustFindLayout(t, w, root, "bm-iconpick-default")

	t.Logf("scroll w=%.1f gridW=%.1f first.x=%.1f cancel.right=%.1f",
		scroll.Shape.Width, iconPickGridWidth(), first.Shape.X,
		cancel.Shape.X+cancel.Shape.Width)

	if d := scroll.Shape.Width - iconPickGridWidth(); d > 1 || d < -1 {
		t.Fatalf("scroll should match icon grid width: scroll=%.1f grid=%.1f",
			scroll.Shape.Width, iconPickGridWidth())
	}
	if leftGap := first.Shape.X - scroll.Shape.X; leftGap > 2 {
		t.Fatalf("first icon should sit on the scroll's left edge, gap=%.1f", leftGap)
	}
	if cancel.Shape.Y < scroll.Shape.Y+scroll.Shape.Height-0.5 {
		t.Fatalf("cancel should sit below the icon grid: cancel.y=%.1f scroll.bottom=%.1f",
			cancel.Shape.Y, scroll.Shape.Y+scroll.Shape.Height)
	}
	gap := (scroll.Shape.X + scroll.Shape.Width) - (cancel.Shape.X + cancel.Shape.Width)
	if gap > 2 || gap < -1 {
		t.Fatalf("cancel should hug the content's right edge, gap=%.1f", gap)
	}

	ids := w.ResolveID("bm-iconpick-cancel")
	if err := w.TestClick(ids[0]); err != nil {
		t.Fatal(err)
	}
	w.TestRender(nil)
	if len(w.ResolveID("bm-iconpick-cancel")) != 0 {
		t.Fatal("dialog still open after clicking cancel")
	}
}

func TestColorPickerHugsContent(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)
	w := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  640,
		Height: 640,
		State:  &State{},
		OnInit: func(win *gui.Window) {
			win.SetView(func(*gui.Window) gui.View {
				return gui.Column(layout.Flush(gui.ContainerCfg{Sizing: gui.FillFill}))
			})
			openColorPicker(win)
		},
	})
	png := filepath.Join(t.TempDir(), "color-picker.png")
	if err := soft.RenderToPNG(w, 2, png); err != nil {
		t.Fatal(err)
	}
	root := w.TestRender(nil)
	picker := mustFindLayout(t, w, root, "bm-color-picker")
	okBtn := mustFindLayout(t, w, root, "bm-color-ok")

	t.Logf("picker x=%.1f w=%.1f ok.right=%.1f slack=%.1f",
		picker.Shape.X, picker.Shape.Width,
		okBtn.Shape.X+okBtn.Shape.Width,
		(picker.Shape.X+picker.Shape.Width)-(okBtn.Shape.X+okBtn.Shape.Width))

	slack := (picker.Shape.X + picker.Shape.Width) - (okBtn.Shape.X + okBtn.Shape.Width)
	if slack > 2 || slack < -1 {
		t.Fatalf("OK should hug the ColorPicker's right edge, slack=%.1f", slack)
	}
}
