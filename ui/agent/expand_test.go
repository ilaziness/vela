package agent

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/ui/agent/model"
	"github.com/ilaziness/vela/ui/app"
)

// accordionMessage is an assistant turn with one reasoning block and one
// tool card, so both collapsible cards are in the tree.
func accordionMessage() (*model.Chat, *model.Message) {
	chat := model.NewChat("sess-accordion")
	msg := &model.Message{
		ID:   "a1",
		Role: model.RoleAssistant,
		Blocks: []*model.Block{
			{Kind: model.BlockReasoning, Text: "先看看当前网络出口 IP，再分析路由。"},
			{Kind: model.BlockTool, Tool: &model.ToolCall{
				ID:     "call-1",
				Name:   "run_ssh_command",
				Input:  json.RawMessage(`{"command":"curl -4 -s https://api.ipify.org"}`),
				Output: json.RawMessage(`"113.95.146.142"`),
				Status: model.ToolSuccess,
			}},
			{Kind: model.BlockText, Text: "公网 IPv4：113.95.146.142"},
		},
		Time: time.Date(2026, 12, 4, 11, 54, 0, 0, time.Local).Unix(),
	}
	chat.Messages = []*model.Message{msg}
	return chat, msg
}

// renderBubble lays one assistant message out and returns the window with
// its layout, so a test can measure the cards inside it. It renders a
// frame as well, which is what wires the animation bindings.
func renderBubble(t *testing.T, st *app.State, msg *model.Message) (*gui.Window, *gui.Layout) {
	t.Helper()
	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  520,
		Height: 500,
		State:  st,
		OnInit: func(w *gui.Window) {
			w.SetView(func(w *gui.Window) gui.View {
				s := gui.State[app.State](w)
				return gui.Column(gui.ContainerCfg{
					Sizing:  gui.FillFill,
					Padding: gui.PadAll(8),
					Content: []gui.View{messageView(w, &app.Controller{}, s, s.AgentChat, msg)},
				})
			})
		},
	})
	if err := soft.RenderToPNG(win, 2, filepath.Join(t.TempDir(), "bubble.png")); err != nil {
		t.Fatal(err)
	}
	return win, win.TestRender(nil)
}

// panelHeight measures one collapsible card in the rendered tree.
func panelHeight(t *testing.T, win *gui.Window, root *gui.Layout, key string) float32 {
	t.Helper()
	return mustFindByLeaf(t, win, root, "agent-"+key).Shape.Height
}

// bodyHeight measures the clipped body box of one collapsible card.
func bodyHeight(t *testing.T, win *gui.Window, root *gui.Layout, key string) float32 {
	t.Helper()
	return mustFindByLeaf(t, win, root, "agent-"+key+"-body").Shape.Height
}

// The card has to grow and shrink with its body: ExpandPanel alone only
// flips the body between laid out and Invisible, which snaps the height.
func TestReasoningCardAccordion(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)
	key := "reasoning-a1-0"

	chat, msg := accordionMessage()
	st := &app.State{AgentChat: chat}
	win, root := renderBubble(t, st, msg)
	collapsed := panelHeight(t, win, root, key)

	// The toggle opens the card and starts the height tween.
	toggleExpand(win, key)
	if !st.AgentCards[key].Open {
		t.Fatal("toggle did not open the card")
	}
	if !win.HasAnimation(expandAnimID(key)) {
		t.Fatal("toggle did not start the accordion tween")
	}

	// First frame: the body is clipped to nothing while it is measured,
	// so the card does not flash open before the tween starts. The 1px
	// clip box is the only slack left over the collapsed card.
	root = win.TestRender(nil)
	measured := st.AgentCards[key].Height
	if measured <= 0 {
		t.Fatal("body height was not measured")
	}
	if h := panelHeight(t, win, root, key); h > collapsed+4 {
		t.Fatalf("first frame h=%.1f, want ~collapsed %.1f", h, collapsed)
	}

	// Mid-tween: the card sits between the two heights and its body is
	// clipped, so the content cannot paint outside the card.
	st.AgentCards[key].Progress = 0.5
	root = win.TestRender(nil)
	half := panelHeight(t, win, root, key)
	halfBody := bodyHeight(t, win, root, key)
	if half <= collapsed+2 || half >= collapsed+measured {
		t.Fatalf("half h=%.1f, want between %.1f and %.1f", half, collapsed, collapsed+measured)
	}
	if want := measured * 0.5; halfBody < want-0.5 || halfBody > want+1 {
		t.Fatalf("half body h=%.1f, want ~%.1f", halfBody, want)
	}

	// Settled open: no tween left, so the body is not clipped.
	win.AnimationRemove(expandAnimID(key))
	st.AgentCards[key].Progress = 1
	root = win.TestRender(nil)
	if open := panelHeight(t, win, root, key); open <= half {
		t.Fatalf("open h=%.1f, want above half %.1f", open, half)
	}
	if got := bodyHeight(t, win, root, key); got != measured {
		t.Fatalf("open body h=%.1f, want measured %.1f", got, measured)
	}

	// Collapse eases back and drops the body at the end.
	toggleExpand(win, key)
	if st.AgentCards[key].Open {
		t.Fatal("toggle did not close the card")
	}
	win.AnimationRemove(expandAnimID(key))
	st.AgentCards[key].Progress = 0
	root = win.TestRender(nil)
	if got := panelHeight(t, win, root, key); got != collapsed {
		t.Fatalf("re-collapsed h=%.1f, want %.1f", got, collapsed)
	}
}

// The tween is retired a frame before its deferred final value reaches
// the state, and a window reset can drop a tween outright. Neither may
// leave the body painted: a card past its animation rests at the open
// state its own value names, whatever progress it kept.
func TestCardIgnoresStaleProgress(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)
	key := "reasoning-a1-0"

	chat, msg := accordionMessage()
	st := &app.State{
		AgentChat:  chat,
		AgentCards: map[string]*app.AgentCard{},
	}
	win, root := renderBubble(t, st, msg)
	collapsed := panelHeight(t, win, root, key)

	cardState(st, key).Open = true
	root = win.TestRender(nil)
	open := panelHeight(t, win, root, key)
	if open <= collapsed {
		t.Fatalf("open h=%.1f, want above collapsed %.1f", open, collapsed)
	}

	// Collapse target, tween gone, progress left where the last tick put
	// it — the frame that used to flash the body at full height.
	cardState(st, key).Open = false
	cardState(st, key).Progress = 0.05
	root = win.TestRender(nil)
	if got := panelHeight(t, win, root, key); got != collapsed {
		t.Fatalf("stale progress h=%.1f, want the closed card %.1f", got, collapsed)
	}

	// The mirror case: a full progress value left behind by a dropped
	// expand tween must not keep the card open either.
	cardState(st, key).Progress = 1
	root = win.TestRender(nil)
	if got := panelHeight(t, win, root, key); got != collapsed {
		t.Fatalf("stale open h=%.1f, want the closed card %.1f", got, collapsed)
	}
}

func TestExpandBodyHeight(t *testing.T) {
	// An unknown body starts at 1px so it still arranges and measures.
	if got := expandBodyHeight(0, 0.5); got != 1 {
		t.Fatalf("unmeasured height = %.1f, want 1", got)
	}
	if got := expandBodyHeight(40, 0); got != 1 {
		t.Fatalf("closed height = %.1f, want 1", got)
	}
	if got := expandBodyHeight(40, 0.5); got != 20 {
		t.Fatalf("half height = %.1f, want 20", got)
	}
	if got := expandBodyHeight(40, 1); got != 40 {
		t.Fatalf("open height = %.1f, want 40", got)
	}
}
