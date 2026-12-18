package settings

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/internal/keybind"
)

func TestKeybindingsTableFixedColumns(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)

	sample := []keybind.Info{
		{Action: "terminal.find", Label: "查找", Category: "终端", Keys: "Ctrl+Shift+F"},
		{Action: "terminal.copy", Label: "复制", Category: "终端", Keys: "Ctrl+Shift+C"},
		{Action: "panel.quickConnect", Label: "打开/关闭快速连接栏", Category: "面板", Keys: "Ctrl+B"},
	}

	narrow := measureKeybindTable(t, 900, sample)
	wide := measureKeybindTable(t, 1200, sample)

	t.Logf("900: tableW=%.1f cols=%v resetX=%.1f hScroll=%.1f textBias=%.1f",
		narrow.tableW, narrow.cols, narrow.resetX, narrow.hScroll, narrow.textBias)
	t.Logf("1200: tableW=%.1f cols=%v resetX=%.1f hScroll=%.1f textBias=%.1f",
		wide.tableW, wide.cols, wide.resetX, wide.hScroll, wide.textBias)

	if narrow.hScroll != 0 || wide.hScroll != 0 {
		t.Fatalf("horizontal scroll should be unused, got narrow=%.1f wide=%.1f",
			narrow.hScroll, wide.hScroll)
	}
	for i := range narrow.cols {
		if math.Abs(float64(wide.cols[i]-narrow.cols[i])) > 1 {
			t.Fatalf("col[%d] grew with window: 900=%.1f 1200=%.1f",
				i, narrow.cols[i], wide.cols[i])
		}
	}
	if math.Abs(float64(wide.resetX-narrow.resetX)) > 2 {
		t.Fatalf("reset button X shifted with window: 900=%.1f 1200=%.1f",
			narrow.resetX, wide.resetX)
	}
	if math.Abs(float64(wide.tableW-narrow.tableW)) > 2 {
		t.Fatalf("table width grew with window: 900=%.1f 1200=%.1f",
			narrow.tableW, wide.tableW)
	}
	// FitFill chrome stays near column sum (+ scrollbar gutter), not pane-wide.
	if narrow.tableW > 800 {
		t.Fatalf("table width=%.1f looks pane-filling, want fit-to-columns", narrow.tableW)
	}
	// Text should sit near vertical middle of its cell (bias toward top
	// was the bug when sharing a row with the taller reset button).
	if math.Abs(float64(narrow.textBias)) > 4 {
		t.Fatalf("action text vertical bias=%.1f, want near 0 (centered)", narrow.textBias)
	}
}

type keybindTableGeom struct {
	cols     []float32
	resetX   float32
	hScroll  float32
	tableW   float32
	textBias float32
}

func measureKeybindTable(t *testing.T, winW int, sample []keybind.Info) keybindTableGeom {
	t.Helper()
	st := &State{Keybindings: sample, loaded: true}
	d := &Deps{}
	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  winW,
		Height: 520,
		State:  st,
		OnInit: func(w *gui.Window) {
			w.SetView(func(w *gui.Window) gui.View {
				return panelKeybindings(w, d, gui.State[State](w))
			})
		},
	})
	png := filepath.Join(t.TempDir(), "keybindings.png")
	if err := soft.RenderToPNG(win, 2, png); err != nil {
		t.Fatal(err)
	}

	root := win.TestRender(nil)
	tableIDs := win.ResolveID("settings-keybindings-table")
	if len(tableIDs) == 0 {
		t.Fatal("ResolveID(settings-keybindings-table) empty")
	}
	table, ok := root.FindByID(tableIDs[0])
	if !ok || table.Shape == nil {
		t.Fatal("table layout missing")
	}
	body, ok := root.FindByID(gui.ScopeID(tableIDs[0], "scroll"))
	if !ok || body.Shape == nil || len(body.Children) == 0 {
		t.Fatal("table body scroll missing")
	}
	row := &body.Children[0]

	var cols []float32
	var actionCell *gui.Layout
	for i := range row.Children {
		c := &row.Children[i]
		if c.Shape != nil && c.Shape.A11YRole == gui.AccessRoleGridCell {
			if actionCell == nil {
				actionCell = c
			}
			cols = append(cols, c.Shape.Width)
		}
	}
	if len(cols) != 3 {
		t.Fatalf("body cells=%d, want 3", len(cols))
	}

	reset := mustFind(t, win, root, "settings-kb-reset-terminal.find")
	textBias := float32(0)
	if actionCell != nil && actionCell.Shape != nil {
		textBias = textVerticalBias(actionCell)
	}

	bodyID := gui.ScopeID(tableIDs[0], "scroll")
	win.ScrollHorizontalTo(bodyID, -100000)
	_ = win.TestRender(nil)
	hOff, _, err := win.TestScrollOffset(bodyID)
	if err != nil {
		t.Fatal(err)
	}

	return keybindTableGeom{
		cols:     cols,
		resetX:   reset.Shape.X,
		hScroll:  hOff,
		tableW:   table.Shape.Width,
		textBias: textBias,
	}
}

// textVerticalBias is (textCenterY - cellCenterY). Near 0 means centered;
// negative means text sits high in the cell.
func textVerticalBias(cell *gui.Layout) float32 {
	text := deepestText(cell)
	if text == nil || text.Shape == nil || cell.Shape == nil {
		return 0
	}
	cellMid := cell.Shape.Y + cell.Shape.Height/2
	textMid := text.Shape.Y + text.Shape.Height/2
	return textMid - cellMid
}

func deepestText(ly *gui.Layout) *gui.Layout {
	if ly == nil {
		return nil
	}
	if ly.Shape != nil && ly.Shape.A11YRole == gui.AccessRoleStaticText {
		return ly
	}
	for i := range ly.Children {
		if found := deepestText(&ly.Children[i]); found != nil {
			return found
		}
	}
	return nil
}

// mustFind resolves a leaf and returns its laid-out entry.
func mustFind(t *testing.T, win *gui.Window, root *gui.Layout, leaf string) *gui.Layout {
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
