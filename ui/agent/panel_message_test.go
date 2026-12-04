package agent

import (
	"path/filepath"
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
	st := &app.State{AgentChat: chat}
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
