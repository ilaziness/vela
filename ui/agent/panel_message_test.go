package agent

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/ui/agent/model"
	"github.com/ilaziness/vela/ui/app"
)

func TestUserMessageMetaOrder(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)

	chat := model.NewChat("sess-meta")
	msg := &model.Message{
		ID:     "u1",
		Role:   model.RoleUser,
		Blocks: []*model.Block{{Kind: model.BlockText, Text: "看下这两个图片的内容"}},
		Time:   time.Date(2026, 12, 4, 11, 54, 0, 0, time.Local).Unix(),
	}
	chat.Messages = []*model.Message{msg}

	win, root := renderMessage(t, chat, msg, "agent-msg-meta-user.png")
	resend := mustFindByLeaf(t, win, root, "agent-resend-u1")
	copyBtn := mustFindByLeaf(t, win, root, "agent-copy-u1")
	timeLy := mustFindByLeaf(t, win, root, "agent-time-u1")

	t.Logf("resend x=%.1f w=%.1f copy x=%.1f w=%.1f time x=%.1f w=%.1f",
		resend.Shape.X, resend.Shape.Width, copyBtn.Shape.X, copyBtn.Shape.Width,
		timeLy.Shape.X, timeLy.Shape.Width)

	if !(resend.Shape.X < copyBtn.Shape.X && copyBtn.Shape.X < timeLy.Shape.X) {
		t.Fatalf("want resend < copy < time, got resend=%.1f copy=%.1f time=%.1f",
			resend.Shape.X, copyBtn.Shape.X, timeLy.Shape.X)
	}
	assertCompactMetaButton(t, "copy", copyBtn)
	assertCompactMetaButton(t, "resend", resend)
}

func TestAssistantMessageMetaOrder(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)

	chat := model.NewChat("sess-meta")
	msg := &model.Message{
		ID:     "a1",
		Role:   model.RoleAssistant,
		Blocks: []*model.Block{{Kind: model.BlockText, Text: "这是助手回复。"}},
		Time:   time.Date(2026, 12, 4, 11, 55, 0, 0, time.Local).Unix(),
	}
	chat.Messages = []*model.Message{msg}

	win, root := renderMessage(t, chat, msg, "agent-msg-meta-assistant.png")
	if ids := win.ResolveID("agent-resend-a1"); len(ids) > 0 {
		t.Fatalf("assistant bubble must not have resend, resolved %v", ids)
	}
	copyBtn := mustFindByLeaf(t, win, root, "agent-copy-a1")
	timeLy := mustFindByLeaf(t, win, root, "agent-time-a1")

	t.Logf("time x=%.1f copy x=%.1f w=%.1f", timeLy.Shape.X, copyBtn.Shape.X, copyBtn.Shape.Width)

	if !(timeLy.Shape.X < copyBtn.Shape.X) {
		t.Fatalf("want time < copy, got time=%.1f copy=%.1f", timeLy.Shape.X, copyBtn.Shape.X)
	}
	assertCompactMetaButton(t, "copy", copyBtn)
}

func renderMessage(t *testing.T, chat *model.Chat, msg *model.Message, pngName string) (*gui.Window, *gui.Layout) {
	t.Helper()
	return renderMessageState(t, &app.State{AgentChat: chat}, msg, pngName)
}

// renderMessageState renders one message with a prepared state, so a test can
// pre-open a card (its body only exists while open).
func renderMessageState(t *testing.T, st *app.State, msg *model.Message, pngName string) (*gui.Window, *gui.Layout) {
	t.Helper()
	ctrl := &app.Controller{}
	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  420,
		Height: 280,
		State:  st,
		OnInit: func(w *gui.Window) {
			w.SetView(func(w *gui.Window) gui.View {
				s := gui.State[app.State](w)
				return messageView(w, ctrl, s, s.AgentChat, msg)
			})
		},
	})
	png := filepath.Join(t.TempDir(), pngName)
	if err := soft.RenderToPNG(win, 2, png); err != nil {
		t.Fatal(err)
	}
	return win, win.TestRender(nil)
}

// Default ghost buttons use 12px left/right inset; caption actions should
// stay well below that (2×4 plus ~24px of CJK caption text).
func assertCompactMetaButton(t *testing.T, name string, ly *gui.Layout) {
	t.Helper()
	if ly.Shape.Width > 40 {
		t.Fatalf("%s button width=%.1f, want compact caption action (<=40)", name, ly.Shape.Width)
	}
}

func mustFindByLeaf(t *testing.T, win *gui.Window, root *gui.Layout, leaf string) *gui.Layout {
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

// TestChatTextSelectable pins which bubble text takes part in selection:
// assistant markdown, the user's own text and a tool card's body/output are
// selectable content, while the expandable card heads and reasoning bodies
// stay plain (they are controls, not copyable text).
func TestChatTextSelectable(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)

	t.Run("assistant markdown copies with ctrl a c", func(t *testing.T) {
		const body = "这是助手回复。"
		chat := model.NewChat("sess-select")
		msg := &model.Message{
			ID:     "a1",
			Role:   model.RoleAssistant,
			Blocks: []*model.Block{{Kind: model.BlockText, Text: body}},
		}
		chat.Messages = []*model.Message{msg}

		win, root := renderMessage(t, chat, msg, "agent-select-md.png")
		mdID := mustResolveID(t, win, "agent-md-a1-0")
		ly, ok := root.FindByID(mdID)
		if !ok || ly.Shape == nil || !ly.Shape.Focusable {
			t.Fatalf("assistant markdown must be selectable, layout=%v", ok)
		}
		t.Logf("markdown x=%.1f y=%.1f w=%.1f h=%.1f", ly.Shape.X, ly.Shape.Y,
			ly.Shape.Width, ly.Shape.Height)

		var copied string
		win.SetClipboardFn(func(s string) { copied = s })
		if err := win.TestKey(mdID, gui.KeyA, gui.ModCtrl); err != nil {
			t.Fatal(err)
		}
		if err := win.TestKey(mdID, gui.KeyC, gui.ModCtrl); err != nil {
			t.Fatal(err)
		}
		if strings.TrimSpace(copied) != body {
			t.Fatalf("clipboard=%q, want %q", copied, body)
		}
	})

	t.Run("user text is selectable", func(t *testing.T) {
		chat := model.NewChat("sess-select")
		msg := &model.Message{
			ID:     "u1",
			Role:   model.RoleUser,
			Blocks: []*model.Block{{Kind: model.BlockText, Text: "看下这两个图片的内容"}},
		}
		chat.Messages = []*model.Message{msg}

		win, root := renderMessage(t, chat, msg, "agent-select-user.png")
		ly := mustFindByLeaf(t, win, root, "agent-msg-text-u1")
		if !ly.Shape.Focusable {
			t.Fatal("user message text must be selectable")
		}
	})

	t.Run("tool card body and output", func(t *testing.T) {
		chat := model.NewChat("sess-select")
		msg := &model.Message{
			ID:   "a2",
			Role: model.RoleAssistant,
			Blocks: []*model.Block{
				{Kind: model.BlockReasoning, Text: "先看目录。"},
				{Kind: model.BlockTool, Tool: &model.ToolCall{
					ID:     "c1",
					Name:   "run_ssh_command",
					Input:  json.RawMessage(`{"command":"ls -la"}`),
					Output: json.RawMessage(`"total 0"`),
					Status: model.ToolSuccess,
				}},
			},
		}
		chat.Messages = []*model.Message{msg}
		// The bodies only exist while their cards are open.
		st := &app.State{AgentChat: chat, AgentCards: map[string]*app.AgentCard{
			"reasoning-a2-0": {Open: true},
			"tool-c1-out":    {Open: true},
		}}

		win, root := renderMessageState(t, st, msg, "agent-select-tool.png")
		if ly := mustFindByLeaf(t, win, root, "agent-tool-in-c1"); !ly.Shape.Focusable {
			t.Fatal("tool input text must be selectable")
		}
		if ly := mustFindByLeaf(t, win, root, "agent-tool-out-c1"); !ly.Shape.Focusable {
			t.Fatal("tool output must be selectable")
		}

		// A card's panel is a toggle target, never selectable text; the
		// reasoning body adds nothing focusable either.
		if ly := mustFindByLeaf(t, win, root, "agent-tool-c1-out"); ly.Shape.Focusable {
			t.Fatal("tool output card panel must not be focusable")
		}
		reasoning := mustFindByLeaf(t, win, root, "agent-reasoning-a2-0")
		assertNoFocusable(t, reasoning, "reasoning card")
	})
}

func mustResolveID(t *testing.T, win *gui.Window, leaf string) string {
	t.Helper()
	ids := win.ResolveID(leaf)
	if len(ids) == 0 {
		t.Fatalf("ResolveID(%q) empty", leaf)
	}
	return ids[0]
}

func assertNoFocusable(t *testing.T, ly *gui.Layout, where string) {
	t.Helper()
	if ly.Shape != nil && ly.Shape.Focusable {
		t.Fatalf("%s must not be selectable", where)
	}
	for i := range ly.Children {
		assertNoFocusable(t, &ly.Children[i], where)
	}
}

// TestToolLabel pins the user-facing tool names: builtins are localized and
// unknown (MCP) names fall back to a readable form instead of the raw id.
func TestToolLabel(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)
	t.Cleanup(func() { i18n.SetLanguage(i18n.LangEn) })

	// Every builtin mapping resolves to real copy, not the key or the raw id.
	for name, key := range toolLabelKeys {
		if got := toolLabel(name); got == key || got == name {
			t.Errorf("toolLabel(%q) = %q, want localized copy", name, got)
		}
	}
	if got := toolLabel("run_ssh_command"); got != "执行 SSH 命令" {
		t.Errorf("zh toolLabel = %q, want 执行 SSH 命令", got)
	}
	if got := toolLabel(""); got != "工具" {
		t.Errorf("toolLabel(\"\") = %q, want 工具", got)
	}
	if got := toolLabel("github_search_repositories"); got != "Github search repositories" {
		t.Errorf("unknown tool label = %q, want humanized name", got)
	}

	i18n.SetLanguage(i18n.LangEn)
	if got := toolLabel("run_ssh_command"); got != "Run SSH command" {
		t.Errorf("en toolLabel = %q, want Run SSH command", got)
	}
}

// TestToolCardFriendlyName renders one tool card and reads back the header
// text, so the raw tool id never reaches the transcript.
func TestToolCardFriendlyName(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)
	t.Cleanup(func() { i18n.SetLanguage(i18n.LangEn) })

	chat := model.NewChat("sess-tool-name")
	msg := &model.Message{
		ID:   "a1",
		Role: model.RoleAssistant,
		Blocks: []*model.Block{
			{Kind: model.BlockTool, Tool: &model.ToolCall{
				ID:     "c1",
				Name:   "run_ssh_command",
				Input:  json.RawMessage(`{"command":"date"}`),
				Output: json.RawMessage(`"Fri Dec 19 10:00:00 CST 2026"`),
				Status: model.ToolSuccess,
			}},
		},
	}
	chat.Messages = []*model.Message{msg}

	win, root := renderMessageState(t, &app.State{AgentChat: chat}, msg, "agent-tool-name.png")
	ly := mustFindByLeaf(t, win, root, "agent-tool-name-c1")
	if ly.Shape.TC == nil || ly.Shape.TC.Text != "执行 SSH 命令" {
		t.Fatalf("tool card name = %+v, want 执行 SSH 命令", ly.Shape.TC)
	}
	t.Logf("tool name x=%.1f y=%.1f w=%.1f h=%.1f", ly.Shape.X, ly.Shape.Y,
		ly.Shape.Width, ly.Shape.Height)
}
