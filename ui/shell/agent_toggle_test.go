package shell_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/ui/app"
	"github.com/ilaziness/vela/ui/shell"
)

const geomEps float32 = 1

// TestAgentToggleKeepsStageIDs guards the unconditional splitter: it puts the
// stage under the "agent-split"/"pane:first" scopes, and focus, blur tracking
// and scroll offsets are keyed by effective ID, so building it only while the
// assistant is open re-keyed the whole stage on every toggle.
func TestAgentToggleKeepsStageIDs(t *testing.T) {
	st := &app.State{}
	w := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  1000,
		Height: 700,
		State:  st,
	})
	closed := collectEffectiveIDs(t, w)
	// The stage is scoped even with the assistant closed; an unscoped
	// "session-tabs" here means the splitter came back conditionally.
	if _, ok := closed["agent-split:pane:first:session-tabs"]; !ok {
		t.Fatalf("stage is not under the splitter scope while the assistant is closed")
	}

	st.AgentOpen = true
	open := collectEffectiveIDs(t, w)
	st.AgentOpen = false
	closedAgain := collectEffectiveIDs(t, w)

	assertIDsKept(t, closed, open, "opening the assistant")
	assertIDsKept(t, closed, closedAgain, "closing it again")
}

func TestAgentToggleKeepsStageIDsFrameless(t *testing.T) {
	st := &app.State{Frameless: true}
	w := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  1000,
		Height: 700,
		State:  st,
	})
	closed := collectEffectiveIDs(t, w)
	if _, ok := closed["session-tabs"]; !ok {
		t.Fatal("frameless tab bar missing while the assistant is closed")
	}
	for id := range closed {
		if strings.HasPrefix(id, "agent-split:pane:first:") && strings.HasSuffix(id, "session-tabs") {
			t.Fatalf("frameless tab bar is under the splitter: %q", id)
		}
	}
	if !hasIDPrefix(closed, "agent-split:pane:first:connect-proto-") {
		t.Fatal("connect form is not under the splitter scope")
	}

	st.AgentOpen = true
	open := collectEffectiveIDs(t, w)
	st.AgentOpen = false
	closedAgain := collectEffectiveIDs(t, w)

	assertIDsKept(t, closed, open, "opening the assistant")
	assertIDsKept(t, closed, closedAgain, "closing it again")
}

func TestAgentPanelGeometryFramed(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)
	st := &app.State{AgentOpen: true}
	w, root := renderShell(t, st, "agent-geom-framed.png")
	tabs := mustShape(t, w, root, "session-tabs")
	hdr := mustShape(t, w, root, "agent-header")
	if absDiff(hdr.Y, tabs.Y) > geomEps {
		t.Fatalf("framed agent-header Y=%.1f tab Y=%.1f, want same row", hdr.Y, tabs.Y)
	}
}

func TestAgentPanelGeometryFrameless(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)
	st := &app.State{Frameless: true, AgentOpen: true}
	w, root := renderShell(t, st, "agent-geom-frameless.png")
	tabs := mustShape(t, w, root, "session-tabs")
	split := mustShape(t, w, root, "agent-split")
	hdr := mustShape(t, w, root, "agent-header")

	if hdr.Y+geomEps < tabs.Y+tabs.Height {
		t.Fatalf("frameless agent-header Y=%.1f sits in the tab row (tab y=%.1f h=%.1f)",
			hdr.Y, tabs.Y, tabs.Height)
	}
	if absDiff(tabs.X, split.X) > geomEps {
		t.Fatalf("frameless tab X=%.1f split X=%.1f, want full-width align", tabs.X, split.X)
	}
	tabRight := tabs.X + tabs.Width
	splitRight := split.X + split.Width
	if absDiff(tabRight, splitRight) > geomEps {
		t.Fatalf("frameless tab right=%.1f split right=%.1f, want full-width align", tabRight, splitRight)
	}
	hdrRight := hdr.X + hdr.Width
	if absDiff(hdrRight, splitRight) > geomEps {
		t.Fatalf("frameless agent-header right=%.1f split right=%.1f, want docked to the right pane",
			hdrRight, splitRight)
	}
	if hdr.X <= split.X+split.Width/2 {
		t.Fatalf("frameless agent-header X=%.1f not in the right half of the split (x=%.1f w=%.1f)",
			hdr.X, split.X, split.Width)
	}
}

func collectEffectiveIDs(t *testing.T, w *gui.Window) map[string]struct{} {
	t.Helper()
	w.TestRender(func(win *gui.Window) gui.View {
		return shell.Root(win, &app.Controller{}, shell.Chrome{})
	})
	ids := make(map[string]struct{})
	for _, id := range w.EffectiveIDs() {
		ids[id] = struct{}{}
	}
	return ids
}

func renderShell(t *testing.T, st *app.State, pngName string) (*gui.Window, *gui.Layout) {
	t.Helper()
	w := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  1000,
		Height: 700,
		State:  st,
	})
	root := w.TestRender(func(win *gui.Window) gui.View {
		return shell.Root(win, &app.Controller{}, shell.Chrome{})
	})
	png := filepath.Join(t.TempDir(), pngName)
	if err := soft.RenderToPNG(w, 2, png); err != nil {
		t.Fatal(err)
	}
	return w, root
}

func mustShape(t *testing.T, w *gui.Window, root *gui.Layout, leaf string) *gui.Shape {
	t.Helper()
	ids := w.ResolveID(leaf)
	if len(ids) == 0 {
		t.Fatalf("ResolveID(%q) empty", leaf)
	}
	for _, id := range ids {
		if ly, ok := root.FindByID(id); ok && ly.Shape != nil {
			return ly.Shape
		}
	}
	t.Fatalf("no layout for leaf %q (resolved %v)", leaf, ids)
	return nil
}

func assertIDsKept(t *testing.T, before, after map[string]struct{}, step string) {
	t.Helper()
	for id := range before {
		if _, ok := after[id]; !ok {
			t.Errorf("%s dropped stage ID %q", step, id)
		}
	}
}

func hasIDPrefix(ids map[string]struct{}, prefix string) bool {
	for id := range ids {
		if strings.HasPrefix(id, prefix) {
			return true
		}
	}
	return false
}

func absDiff(a, b float32) float32 {
	if a > b {
		return a - b
	}
	return b - a
}
