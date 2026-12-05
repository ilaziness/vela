package app

import (
	"testing"

	"github.com/ilaziness/vela/internal/agent"
	agentmodel "github.com/ilaziness/vela/ui/agent/model"
)

func TestApplySessionTitleUpdatesListWithoutCurrentChat(t *testing.T) {
	c := &Controller{}
	st := &State{
		AgentSessions: []*agent.AISession{
			{ID: "s1", Title: "old"},
			{ID: "s2", Title: "other"},
		},
		AgentChat: agentmodel.NewChat("s2"),
	}
	st.AgentChat.SessionTitle = "other"

	c.applySessionTitle(st, "s1", "refined")

	if st.AgentSessions[0].Title != "refined" {
		t.Fatalf("list title=%q", st.AgentSessions[0].Title)
	}
	if st.AgentChat.SessionTitle != "other" {
		t.Fatalf("header should stay %q, got %q", "other", st.AgentChat.SessionTitle)
	}
}

func TestApplySessionTitleUpdatesCurrentHeader(t *testing.T) {
	c := &Controller{}
	st := &State{
		AgentSessions: []*agent.AISession{
			{ID: "s1", Title: "trunc"},
		},
		AgentChat: agentmodel.NewChat("s1"),
	}
	st.AgentChat.SessionTitle = "trunc"

	c.applySessionTitle(st, "s1", "Nice Title")

	if st.AgentSessions[0].Title != "Nice Title" {
		t.Fatalf("list=%q", st.AgentSessions[0].Title)
	}
	if st.AgentChat.SessionTitle != "Nice Title" {
		t.Fatalf("header=%q", st.AgentChat.SessionTitle)
	}
}
