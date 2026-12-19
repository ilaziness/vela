package session

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/ui/app"
)

func findID(ly *gui.Layout, id string) (*gui.Layout, bool) {
	if ly == nil || ly.Shape == nil {
		return nil, false
	}
	if ly.Shape.ID == id {
		return ly, true
	}
	for i := range ly.Children {
		if found, ok := findID(&ly.Children[i], id); ok {
			return found, true
		}
	}
	return nil, false
}

// textUnder returns the first text drawn at or below ly.
func textUnder(ly *gui.Layout) (string, bool) {
	if ly == nil {
		return "", false
	}
	if ly.Shape != nil && ly.Shape.TC != nil && ly.Shape.TC.Text != "" {
		return ly.Shape.TC.Text, true
	}
	for i := range ly.Children {
		if s, ok := textUnder(&ly.Children[i]); ok {
			return s, true
		}
	}
	return "", false
}

func TestTabChipStatusDotAndEllipsis(t *testing.T) {
	const longTitle = "ss-dever@192.168.82.151:6022-very-long-suffix"
	st := &app.State{
		ActiveTab: "t1",
		Tabs: []app.Tab{
			{ID: "t1", Kind: app.TabSession, Title: longTitle, Status: app.TabStatusConnected, SessID: "s1"},
			{ID: "t2", Kind: app.TabSession, Title: "short", Status: app.TabStatusDisconnected},
			{ID: "t3", Kind: app.TabConnect, Status: app.TabStatusIdle},
		},
	}
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 800, Height: 600, State: st})
	root := w.TestRender(func(win *gui.Window) gui.View {
		return TabBar(win, &app.Controller{})
	})

	// Every chip carries a dot of the fixed 8x8 geometry.
	colors := make(map[string]gui.Color, 3)
	for _, id := range []string{"t1", "t2", "t3"} {
		dot, ok := findID(root, "tab-dot-"+id)
		if !ok || dot.Shape == nil {
			t.Fatalf("missing status dot for %s", id)
		}
		if dot.Shape.Width != tabDotSize || dot.Shape.Height != tabDotSize {
			t.Fatalf("dot %s = %.0fx%.0f, want %.0fx%.0f", id,
				dot.Shape.Width, dot.Shape.Height, tabDotSize, tabDotSize)
		}
		colors[id] = dot.Shape.Color
	}
	// Connected, disconnected and idle must not share a colour.
	if colors["t1"] == colors["t2"] || colors["t1"] == colors["t3"] || colors["t2"] == colors["t3"] {
		t.Fatalf("status dots share colours: %+v", colors)
	}

	// The long title is shortened and never exceeds the label budget.
	btn, ok := findID(root, "tab-t1")
	if !ok {
		t.Fatal("missing title button for t1")
	}
	label, ok := textUnder(btn)
	if !ok {
		t.Fatal("missing title text for t1")
	}
	if label == longTitle {
		t.Fatalf("long title was not shortened: %q", label)
	}
	if !strings.HasSuffix(label, "…") {
		t.Fatalf("shortened title %q does not end in an ellipsis", label)
	}
	if got := w.TextWidth(label, gui.DefaultTextStyle); got > tabTitleBudget {
		t.Fatalf("title %q measures %.0f, budget %.0f", label, got, tabTitleBudget)
	}

	// A short title is left alone.
	btn2, ok := findID(root, "tab-t2")
	if !ok {
		t.Fatal("missing title button for t2")
	}
	if label2, _ := textUnder(btn2); label2 != "short" {
		t.Fatalf("short title = %q, want untouched", label2)
	}
}

// The close X must stay a full-height hit target even though the label and
// close button are packed tight, and the label must not run under it.
func TestTabChipCloseHitArea(t *testing.T) {
	st := &app.State{
		ActiveTab: "t1",
		Tabs:      []app.Tab{{ID: "t1", Kind: app.TabSession, Title: "box", Status: app.TabStatusConnected, SessID: "s1"}},
	}
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 800, Height: 600, State: st})
	root := w.TestRender(func(win *gui.Window) gui.View {
		return TabBar(win, &app.Controller{})
	})

	chip, ok := findID(root, "tab-chip-t1")
	if !ok || chip.Shape == nil {
		t.Fatal("missing chip")
	}
	title, ok := findID(root, "tab-t1")
	if !ok || title.Shape == nil {
		t.Fatal("missing title button")
	}
	closeBtn, ok := findID(root, "tab-close-t1")
	if !ok || closeBtn.Shape == nil {
		t.Fatal("missing close button")
	}

	if closeBtn.Shape.Height != title.Shape.Height {
		t.Fatalf("close hit area height = %.1f, want the chip's %.1f",
			closeBtn.Shape.Height, title.Shape.Height)
	}
	if closeBtn.Shape.X < title.Shape.X+title.Shape.Width {
		t.Fatalf("close button overlaps the label: close x=%.1f, label ends at %.1f",
			closeBtn.Shape.X, title.Shape.X+title.Shape.Width)
	}
	if gap := closeBtn.Shape.X - (title.Shape.X + title.Shape.Width); gap != 0 {
		t.Fatalf("label→close gap = %.1f, want 0 (tight)", gap)
	}
}

// manyTabs builds n connected session tabs with user@host:port titles.
func manyTabs(n int) []app.Tab {
	tabs := make([]app.Tab, n)
	for i := range tabs {
		id := fmt.Sprintf("t%d", i+1)
		tabs[i] = app.Tab{
			ID:     id,
			Kind:   app.TabSession,
			Title:  fmt.Sprintf("user%d@192.168.1.%d:22", i+1, i+1),
			Status: app.TabStatusConnected,
			SessID: id,
		}
	}
	return tabs
}

func tabBarView(win *gui.Window) gui.View {
	return TabBar(win, &app.Controller{})
}

// A tab that itself causes the first overflow still gets its chip: the bar
// reconciles after measuring, and the chip it displaces moves to the end of
// the list, i.e. the end of the ⋮ menu.
func TestNewTabPromotedWhenItCausesOverflow(t *testing.T) {
	i18n.SetLanguage(i18n.LangEn)
	newConnectTab := func(id string) app.Tab { return app.Tab{ID: id, Kind: app.TabConnect} }

	// Probe one chip's width, then pick the narrowest bar that still fits two.
	probe := &app.State{ActiveTab: "c1", Tabs: []app.Tab{newConnectTab("c1")}}
	pw := gui.NewTestWindow(t, gui.WindowCfg{Width: 400, Height: 80, State: probe})
	pw.TestRender(tabBarView)
	pw.TestRender(nil)
	chipW := probe.TabBarMetrics.Chips["tab-chip-c1"]
	if chipW <= 0 {
		t.Fatalf("probe measured chip width %v", chipW)
	}

	st := &app.State{ActiveTab: "c1", Tabs: []app.Tab{newConnectTab("c1"), newConnectTab("c2")}}
	// Two chips plus the ⋮ fit this width, a third chip does not.
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: int(2*chipW) + 60, Height: 80, State: st})
	w.TestRender(tabBarView)
	w.TestRender(nil)
	if st.TabOverflowAt != len(st.Tabs) {
		t.Fatalf("TabOverflowAt=%d of %d: both chips should fit this width", st.TabOverflowAt, len(st.Tabs))
	}

	st.Tabs = append(st.Tabs, newConnectTab("c3"))
	ctrl := &app.Controller{}
	ctrl.ActivateTab(w, "c3")
	// The new chip's width is only known once it has been drawn, so the bar
	// needs a frame to measure it and one more to place it.
	var root *gui.Layout
	for i := 0; i < 4; i++ {
		root = w.TestRender(nil)
	}

	if st.TabOverflowAt != 2 {
		t.Fatalf("TabOverflowAt=%d of %d, want the two last chips", st.TabOverflowAt, len(st.Tabs))
	}
	if got := st.Tabs[1].ID; got != "c3" {
		t.Fatalf("last visible slot holds %q, want the new tab c3", got)
	}
	if got := st.Tabs[2].ID; got != "c2" {
		t.Fatalf("menu ends with %q, want the displaced c2", got)
	}
	if _, ok := findID(root, "tab-chip-c3"); !ok {
		t.Fatal("new tab chip missing from the bar")
	}
	if _, ok := findID(root, "tab-chip-c2"); ok {
		t.Fatal("displaced chip still drawn in the bar")
	}
}

// Many frameless tabs must move into the ⋮ menu instead of shoving the
// chrome controls out, and the strip must take every pixel the controls
// leave (the caption cluster's spacer used to split the bar in half).
func TestTabBarFramelessControlsStayVisible(t *testing.T) {
	i18n.SetLanguage(i18n.LangEn)

	tabs := manyTabs(12)
	st := &app.State{
		Frameless: true,
		ActiveTab: "t1",
		Tabs:      tabs,
	}
	const winW = 480
	w := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  winW,
		Height: 80,
		State:  st,
		OnInit: func(win *gui.Window) {
			win.SetView(tabBarView)
		},
	})
	png := filepath.Join(t.TempDir(), "frameless-tabs-overflow.png")
	if err := soft.RenderToPNG(w, 2, png); err != nil {
		t.Fatal(err)
	}

	// One render measures the bar, the next one lays out the hidden set.
	w.TestRender(nil)
	root := w.TestRender(nil)
	bar, ok := findID(root, "session-tabs")
	if !ok || bar.Shape == nil {
		t.Fatal("missing session-tabs")
	}
	strip, ok := findID(root, "session-tabs-strip")
	if !ok || strip.Shape == nil {
		t.Fatal("missing session-tabs-strip")
	}
	controls, ok := findID(root, "chrome-controls")
	if !ok || controls.Shape == nil {
		t.Fatal("missing chrome-controls")
	}
	add, ok := findID(root, "tab-add")
	if !ok || add.Shape == nil {
		t.Fatal("missing tab-add")
	}
	trigger, ok := findID(root, "tab-overflow-trigger-wrap")
	if !ok || trigger.Shape == nil {
		t.Fatal("missing tab-overflow-trigger-wrap")
	}

	ctrlRight := controls.Shape.X + controls.Shape.Width
	if ctrlRight > bar.Shape.X+bar.Shape.Width+1 {
		t.Fatalf("chrome-controls right=%.1f past session-tabs right=%.1f",
			ctrlRight, bar.Shape.X+bar.Shape.Width)
	}
	if ctrlRight > float32(winW)+1 {
		t.Fatalf("chrome-controls right=%.1f past window width %d", ctrlRight, winW)
	}

	// The strip fills what the caption cluster does not take.
	if gap := bar.Shape.Width - strip.Shape.Width - controls.Shape.Width; gap > 1 || gap < -1 {
		t.Fatalf("strip w=%.1f, bar w=%.1f, controls w=%.1f: strip does not take the leftover",
			strip.Shape.Width, bar.Shape.Width, controls.Shape.Width)
	}

	// The ⋮ really overflows here, and the add button follows it.
	if trigger.Shape.Width <= 0 {
		t.Fatal("overflow trigger missing although the chips overflow")
	}
	if add.Shape.X+1 < trigger.Shape.X+trigger.Shape.Width {
		t.Fatalf("add x=%.1f, trigger right=%.1f: add does not follow the ⋮",
			add.Shape.X, trigger.Shape.X+trigger.Shape.Width)
	}

	// The chips that do not fit are not built at all.
	visible := 0
	for i, tab := range tabs {
		chip, ok := findID(root, "tab-chip-"+tab.ID)
		if ok != (i < st.TabOverflowAt) {
			t.Fatalf("tab %d (%s) drawn=%v, want %v", i, tab.ID, ok, i < st.TabOverflowAt)
		}
		if ok {
			if chip.Shape == nil || chip.Shape.Width <= 0 {
				t.Fatalf("visible chip %s collapsed", tab.ID)
			}
			visible++
		}
	}
	if visible >= len(tabs) {
		t.Fatal("no chip moved into the overflow menu")
	}
	if st.TabOverflowAt != visible {
		t.Fatalf("TabOverflowAt=%d, want the %d visible chips", st.TabOverflowAt, visible)
	}
}

// Framed mode hides the tail the same way: no scroll strip, the ⋮ lists it.
func TestTabBarFramedOverflowHidesTail(t *testing.T) {
	tabs := manyTabs(12)
	st := &app.State{ActiveTab: "t1", Tabs: tabs}
	const winW = 480
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: winW, Height: 80, State: st})
	w.TestRender(tabBarView)
	root := w.TestRender(nil)

	bar, ok := findID(root, "session-tabs")
	if !ok || bar.Shape == nil {
		t.Fatal("missing session-tabs")
	}
	if bar.Shape.Width > float32(winW)+1 {
		t.Fatalf("session-tabs w=%.1f past window width %d", bar.Shape.Width, winW)
	}
	if _, ok := findID(root, "chrome-controls"); ok {
		t.Fatal("framed tab bar should not draw chrome-controls")
	}
	trigger, ok := findID(root, "tab-overflow-trigger-wrap")
	if !ok || trigger.Shape == nil || trigger.Shape.Width <= 0 {
		t.Fatal("overflow trigger clipped although the chips overflow")
	}

	visible := 0
	for i, tab := range tabs {
		if _, drawn := findID(root, "tab-chip-"+tab.ID); drawn != (i < st.TabOverflowAt) {
			t.Fatalf("tab %d (%s) drawn=%v, want %v", i, tab.ID, drawn, i < st.TabOverflowAt)
		}
		if i < st.TabOverflowAt {
			visible++
		}
	}
	if visible <= 0 || visible >= len(tabs) {
		t.Fatalf("visible chips=%d, want a partial bar", visible)
	}
	if st.TabOverflowAt != visible {
		t.Fatalf("TabOverflowAt=%d, want %d", st.TabOverflowAt, visible)
	}
}

// A bar with room to spare keeps the ⋮ out of the tree.
func TestTabBarNoOverflowHidesTrigger(t *testing.T) {
	tabs := manyTabs(3)
	st := &app.State{ActiveTab: "t1", Tabs: tabs}
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 800, Height: 80, State: st})
	w.TestRender(tabBarView)
	root := w.TestRender(nil)

	if _, ok := findID(root, "tab-overflow-trigger-wrap"); ok {
		t.Fatal("overflow trigger drawn although every chip fits")
	}
	for _, tab := range tabs {
		if _, ok := findID(root, "tab-chip-"+tab.ID); !ok {
			t.Fatalf("tab %s missing although every chip fits", tab.ID)
		}
	}
	if st.TabOverflowAt != len(tabs) {
		t.Fatalf("TabOverflowAt=%d, want %d (nothing hidden)", st.TabOverflowAt, len(tabs))
	}
	if st.TabOverflowOpen {
		t.Fatal("menu flagged open with nothing to list")
	}
}

// The ⋮ menu lists exactly the hidden tabs, and picking one swaps it into
// the bar in place of the last chip that fit.
func TestTabOverflowMenuPromotesPickedTab(t *testing.T) {
	i18n.SetLanguage(i18n.LangEn)

	tabs := manyTabs(12)
	st := &app.State{ActiveTab: "t1", Tabs: tabs}
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 480, Height: 700, State: st})
	w.TestRender(tabBarView)
	w.TestRender(nil)

	at := st.TabOverflowAt
	if at <= 0 || at >= len(tabs) {
		t.Fatalf("TabOverflowAt=%d, want a partial bar", at)
	}

	st.TabOverflowOpen = true
	root := w.TestRender(nil)
	menu, ok := findID(root, "tab-overflow-menu")
	if !ok || menu.Shape == nil {
		t.Fatal("missing tab-overflow-menu")
	}
	if menu.Shape.Width <= 0 || menu.Shape.Height <= 0 {
		t.Fatalf("menu %.1fx%.1f, want a drawn dropdown", menu.Shape.Width, menu.Shape.Height)
	}
	for i, tab := range tabs {
		found := len(w.ResolveID("tab-overflow-item-"+tab.ID)) > 0
		if want := i >= at; found != want {
			t.Fatalf("tab %d (%s) listed=%v, want %v", i, tab.ID, found, want)
		}
	}

	picked := tabs[len(tabs)-1].ID
	ids := w.ResolveID("tab-overflow-item-" + picked)
	if err := w.TestClick(ids[0]); err != nil {
		t.Fatalf("click menu item: %v", err)
	}

	if got := st.Tabs[at-1].ID; got != picked {
		t.Fatalf("chip %d = %q, want the picked %q", at-1, got, picked)
	}
	if st.ActiveTab != picked {
		t.Fatalf("ActiveTab=%q, want %q", st.ActiveTab, picked)
	}
	if st.TabOverflowOpen {
		t.Fatal("menu stayed open after a pick")
	}
	if len(w.ResolveID("tab-overflow-menu")) != 0 {
		t.Fatal("menu still drawn after a pick")
	}
}
