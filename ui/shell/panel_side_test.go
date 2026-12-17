package shell_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/ui/app"
	"github.com/ilaziness/vela/ui/shell"
)

// TestToolSidebarEndSidePinsContent guards the SidePanel Side=End
// behaviour on the right dock: mid-slide the panel content must stay
// pinned to the outer (right) edge of the slot, so the panel looks like
// it slides in from the window edge instead of being wiped from the
// right. The panel's own left edge moves with the slot width, so a
// content x that stays at the slot's right edge proves the pin.
func TestToolSidebarEndSidePinsContent(t *testing.T) {
	i18n.SetLanguage("en")
	st := toolSidebarState()
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 1100, Height: 700, State: st})
	render := func(win *gui.Window) gui.View {
		return shell.Root(win, &app.Controller{}, shell.Chrome{})
	}

	open := w.TestRender(render)
	openSb := mustShape(t, w, open, "session-tool-sidebar")
	openPanel := mustShape(t, w, open, "commands-panel-t1")
	if absDiff(openSb.Width, 360) > geomEps {
		t.Fatalf("open sidebar width=%.1f want 360", openSb.Width)
	}

	// Close and look at a mid-slide frame.
	st.Tabs[0].CommandsOpen = false
	w.TestStep(0)
	_ = w.TestRender(nil)
	w.TestStep(60 * time.Millisecond)
	mid := w.TestRender(nil)
	midSb := mustShape(t, w, mid, "session-tool-sidebar")
	if midSb.Width >= 360-geomEps || midSb.Width <= geomEps {
		t.Fatalf("mid-slide sidebar width=%.1f want strictly between 0 and 360", midSb.Width)
	}
	midPanel := mustShape(t, w, mid, "commands-panel-t1")
	// The content keeps its full design width and is clipped, not
	// reflowed: it must still be ~360 wide and anchored at the slot's
	// right edge.
	if midPanel.Width < 300 {
		t.Fatalf("mid-slide panel width=%.1f; content should keep its width and be clipped", midPanel.Width)
	}
	slotRight := midSb.X + midSb.Width
	panelRight := midPanel.X + midPanel.Width
	if absDiff(panelRight, slotRight) > 2 {
		t.Fatalf("mid-slide panel right=%.1f slot right=%.1f; content must pin to the outer edge",
			panelRight, slotRight)
	}

	png := filepath.Join(t.TempDir(), "tool-sidebar-mid-slide.png")
	if err := soft.RenderToPNG(w, 2, png); err != nil {
		t.Fatal(err)
	}
	_ = openPanel
}
