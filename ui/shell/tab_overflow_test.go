package shell_test

import (
	"testing"

	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/ui/app"
)

// overflowState opens more connect tabs than any bar can show, so the tab
// strip really overflows.
func overflowState() *app.State {
	st := &app.State{}
	for i := 0; i < 20; i++ {
		st.OpenConnectTab(nil)
	}
	return st
}

// The overflow menu's outside-press catcher mounts only while the menu is
// open, and mounting it must not re-key the stage: the catcher rides in an
// ID-less stack on purpose.
func TestTabOverflowDismissOverlay(t *testing.T) {
	st := overflowState()
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 1000, Height: 700, State: st})

	// The bar measures itself on one frame and lays the hidden set out on
	// the next, so settle before comparing IDs across the menu toggle.
	collectEffectiveIDs(t, w)
	closed := collectEffectiveIDs(t, w)
	if hasLeafID(closed, "tab-overflow-dismiss") {
		t.Fatal("dismiss catcher mounted while the menu is closed")
	}
	if st.TabOverflowAt <= 0 || st.TabOverflowAt >= len(st.Tabs) {
		t.Fatalf("TabOverflowAt=%d, want a partial bar with %d tabs",
			st.TabOverflowAt, len(st.Tabs))
	}

	st.TabOverflowOpen = true
	open := collectEffectiveIDs(t, w)
	if !hasLeafID(open, "tab-overflow-dismiss") {
		t.Fatal("dismiss catcher missing while the menu is open")
	}
	assertIDsKept(t, closed, open, "opening the overflow menu")

	ids := w.ResolveID("tab-overflow-dismiss")
	if len(ids) == 0 {
		t.Fatal("ResolveID(tab-overflow-dismiss) empty")
	}
	// The catcher covers the whole window, rail and sidebars included.
	for _, id := range ids {
		if ly, ok := w.TestRender(nil).FindByID(id); ok && ly.Shape != nil {
			if ly.Shape.Width < 999 {
				t.Fatalf("dismiss catcher w=%.1f, want the full window width", ly.Shape.Width)
			}
		}
	}
	if err := w.TestClick(ids[0]); err != nil {
		t.Fatalf("click dismiss catcher: %v", err)
	}
	if st.TabOverflowOpen {
		t.Fatal("outside press did not close the overflow menu")
	}
}

// A window wide enough for every chip never mounts the catcher, and the
// menu stays closed.
func TestTabOverflowStaysClosedWithoutOverflow(t *testing.T) {
	st := &app.State{}
	st.OpenConnectTab(nil)
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 1400, Height: 700, State: st})

	// One settled frame first, as a user only ever acts on a laid-out bar.
	collectEffectiveIDs(t, w)
	if st.TabOverflowAt != len(st.Tabs) {
		t.Fatalf("TabOverflowAt=%d, want %d (nothing hidden)", st.TabOverflowAt, len(st.Tabs))
	}

	st.TabOverflowOpen = true
	ids := collectEffectiveIDs(t, w)
	if hasLeafID(ids, "tab-overflow-dismiss") {
		t.Fatal("dismiss catcher mounted with nothing hidden")
	}
	if hasLeafID(ids, "tab-overflow-menu") {
		t.Fatal("overflow menu drawn with nothing hidden")
	}
	if st.TabOverflowOpen {
		t.Fatal("menu left flagged open with nothing hidden")
	}
}

// A tab opened while the bar still fits gets its chip, and the ⋮ stays
// clipped away: the bar must decide from real widths, not from a width the
// pane had in an earlier sizing pass.
func TestTabBarShowsNewlyOpenedTab(t *testing.T) {
	st := &app.State{}
	st.OpenConnectTab(nil)
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 1400, Height: 700, State: st})
	collectEffectiveIDs(t, w)
	collectEffectiveIDs(t, w)

	st.OpenConnectTab(nil)
	collectEffectiveIDs(t, w)
	ids := collectEffectiveIDs(t, w)

	if st.TabOverflowAt != 2 {
		t.Fatalf("TabOverflowAt=%d, want both chips visible", st.TabOverflowAt)
	}
	for _, tab := range st.Tabs {
		if !hasLeafID(ids, "tab-chip-"+tab.ID) {
			t.Fatalf("chip %s missing although the bar has room", tab.ID)
		}
	}
	if hasLeafID(ids, "tab-overflow-trigger-wrap") {
		t.Fatal("⋮ drawn although every chip fits")
	}
}

// A bar with room for every chip must not reorder: a new tab is simply
// appended, so it ends up last instead of before the chip it would have
// swapped with.
func TestNewTabAppendedWhenBarHasRoom(t *testing.T) {
	st := &app.State{}
	st.OpenConnectTab(nil)
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 1400, Height: 700, State: st})
	collectEffectiveIDs(t, w)
	collectEffectiveIDs(t, w)

	before := make([]string, len(st.Tabs))
	for i, tab := range st.Tabs {
		before[i] = tab.ID
	}

	id := st.OpenConnectTab(nil)
	ctrl := &app.Controller{}
	ctrl.ActivateTab(w, id)

	for i, want := range before {
		if got := st.Tabs[i].ID; got != want {
			t.Fatalf("tab %d is %q, want %q: order changed with room to spare", i, got, want)
		}
	}
	if got := st.Tabs[len(st.Tabs)-1].ID; got != id {
		t.Fatalf("last tab is %q, want the new tab %q", got, id)
	}
	collectEffectiveIDs(t, w)
	ids := collectEffectiveIDs(t, w)
	if !hasLeafID(ids, "tab-chip-"+id) {
		t.Fatal("new tab chip missing from the bar")
	}
}

// A tab opened while the bar overflows takes the last visible slot; the
// chip it replaces moves to the end of the list, i.e. the end of the ⋮ menu.
func TestNewTabPromotedIntoBarWhenOverflowing(t *testing.T) {
	st := &app.State{}
	for i := 0; i < 20; i++ {
		st.OpenConnectTab(nil)
	}
	st.ActiveTab = st.Tabs[0].ID
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 1000, Height: 700, State: st})
	collectEffectiveIDs(t, w)
	collectEffectiveIDs(t, w)

	at := st.TabOverflowAt
	if at <= 0 || at >= len(st.Tabs) {
		t.Fatalf("TabOverflowAt=%d of %d, want a partial bar", at, len(st.Tabs))
	}
	displaced := st.Tabs[at-1].ID

	id := st.OpenConnectTab(nil)
	ctrl := &app.Controller{}
	ctrl.ActivateTab(w, id)

	collectEffectiveIDs(t, w)
	ids := collectEffectiveIDs(t, w)

	if got := st.Tabs[at-1].ID; got != id {
		t.Fatalf("last visible slot holds %q, want the new tab %q", got, id)
	}
	if last := st.Tabs[len(st.Tabs)-1].ID; last != displaced {
		t.Fatalf("last tab is %q, want the displaced chip %q", last, displaced)
	}
	if !hasLeafID(ids, "tab-chip-"+id) {
		t.Fatal("new tab chip missing from the bar")
	}
	if hasLeafID(ids, "tab-chip-"+displaced) {
		t.Fatal("displaced chip still drawn in the bar")
	}
}
