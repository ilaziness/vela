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

	t.Logf("scroll x=%.1f y=%.1f w=%.1f h=%.1f cancel x=%.1f y=%.1f w=%.1f h=%.1f",
		scroll.Shape.X, scroll.Shape.Y, scroll.Shape.Width, scroll.Shape.Height,
		cancel.Shape.X, cancel.Shape.Y, cancel.Shape.Width, cancel.Shape.Height)

	if cancel.Shape.Y < scroll.Shape.Y+scroll.Shape.Height-0.5 {
		t.Fatalf("cancel should sit below the icon grid: cancel.y=%.1f scroll.bottom=%.1f",
			cancel.Shape.Y, scroll.Shape.Y+scroll.Shape.Height)
	}
	gap := (scroll.Shape.X + scroll.Shape.Width) - (cancel.Shape.X + cancel.Shape.Width)
	if gap > 2 || gap < -1 {
		t.Fatalf("cancel should hug the content's right edge, gap=%.1f", gap)
	}
	if cancel.Shape.X <= scroll.Shape.X+scroll.Shape.Width/2 {
		t.Fatalf("cancel should be on the right half: cancel.x=%.1f scroll.mid=%.1f",
			cancel.Shape.X, scroll.Shape.X+scroll.Shape.Width/2)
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
