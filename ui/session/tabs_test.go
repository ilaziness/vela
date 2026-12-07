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

// Many frameless tabs must compress inside session-tabs-strip instead of
// shoving chrome-controls past the window edge.
func TestTabBarFramelessControlsStayVisible(t *testing.T) {
	i18n.SetLanguage(i18n.LangEn)

	const n = 12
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
			win.SetView(func(win *gui.Window) gui.View {
				return TabBar(win, &app.Controller{})
			})
		},
	})
	png := filepath.Join(t.TempDir(), "frameless-tabs-overflow.png")
	if err := soft.RenderToPNG(w, 2, png); err != nil {
		t.Fatal(err)
	}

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

	barRight := bar.Shape.X + bar.Shape.Width
	ctrlRight := controls.Shape.X + controls.Shape.Width
	if ctrlRight > barRight+1 {
		t.Fatalf("chrome-controls right=%.1f past session-tabs right=%.1f",
			ctrlRight, barRight)
	}
	if controls.Shape.X+controls.Shape.Width > float32(winW)+1 {
		t.Fatalf("chrome-controls right=%.1f past window width %d",
			controls.Shape.X+controls.Shape.Width, winW)
	}

	var chipsW float32
	for i := range tabs {
		chip, ok := findID(root, "tab-chip-"+tabs[i].ID)
		if !ok || chip.Shape == nil {
			t.Fatalf("missing tab-chip-%s", tabs[i].ID)
		}
		chipsW += chip.Shape.Width
	}
	if strip.Shape.Width >= chipsW {
		t.Fatalf("session-tabs-strip w=%.1f not compressed below chips sum=%.1f",
			strip.Shape.Width, chipsW)
	}
}

// Framed mode still wraps chips in the scroll strip so a crowded bar
// cannot grow past the window.
func TestTabBarFramedStripCompresses(t *testing.T) {
	const n = 12
	tabs := make([]app.Tab, n)
	for i := range tabs {
		id := fmt.Sprintf("t%d", i+1)
		tabs[i] = app.Tab{
			ID:     id,
			Kind:   app.TabSession,
			Title:  fmt.Sprintf("host-%d.example.com", i+1),
			Status: app.TabStatusIdle,
		}
	}
	st := &app.State{ActiveTab: "t1", Tabs: tabs}
	const winW = 480
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: winW, Height: 80, State: st})
	root := w.TestRender(func(win *gui.Window) gui.View {
		return TabBar(win, &app.Controller{})
	})

	bar, ok := findID(root, "session-tabs")
	if !ok || bar.Shape == nil {
		t.Fatal("missing session-tabs")
	}
	strip, ok := findID(root, "session-tabs-strip")
	if !ok || strip.Shape == nil {
		t.Fatal("missing session-tabs-strip")
	}
	if bar.Shape.Width > float32(winW)+1 {
		t.Fatalf("session-tabs w=%.1f past window width %d", bar.Shape.Width, winW)
	}
	if _, ok := findID(root, "chrome-controls"); ok {
		t.Fatal("framed tab bar should not draw chrome-controls")
	}
	var chipsW float32
	for i := range tabs {
		chip, ok := findID(root, "tab-chip-"+tabs[i].ID)
		if !ok || chip.Shape == nil {
			t.Fatalf("missing tab-chip-%s", tabs[i].ID)
		}
		chipsW += chip.Shape.Width
	}
	if strip.Shape.Width >= chipsW {
		t.Fatalf("session-tabs-strip w=%.1f not compressed below chips sum=%.1f",
			strip.Shape.Width, chipsW)
	}
}
