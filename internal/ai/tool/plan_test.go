package tool

import (
	"testing"

	"github.com/firebase/genkit/go/core"
)

func TestNormalizePlan(t *testing.T) {
	p := PlanSnapshot{Title: "  x  ", Tasks: []PlanTask{
		{ID: "", Title: "a", Status: "RUNNING"},
		{ID: "t2", Title: "b", Status: "nope"},
	}}
	normalizePlan(&p)
	if p.Title != "x" {
		t.Fatalf("title=%q", p.Title)
	}
	if p.Tasks[0].ID == "" || p.Tasks[0].Status != "running" {
		t.Fatalf("task0=%+v", p.Tasks[0])
	}
	if p.Tasks[1].Status != "pending" {
		t.Fatalf("task1 status=%q", p.Tasks[1].Status)
	}
}

// TestPlanToolSchemaRequirements keeps task fields required while allowing
// updates to omit the top-level title and reuse the current plan title.
func TestPlanToolSchemaRequirements(t *testing.T) {
	schema := core.InferSchemaMap(PlanSnapshot{})
	rootReq, ok := schema["required"].([]any)
	if !ok || len(rootReq) != 1 || rootReq[0] != "tasks" {
		t.Fatalf("root required fields = %#v, want only tasks", schema["required"])
	}
	props, ok := schema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("missing properties: %#v", schema)
	}
	tasks, ok := props["tasks"].(map[string]any)
	if !ok {
		t.Fatalf("missing tasks schema: %#v", props)
	}
	items, ok := tasks["items"].(map[string]any)
	if !ok {
		t.Fatalf("missing task items schema: %#v", tasks)
	}
	got := map[string]bool{}
	req, _ := items["required"].([]any)
	for _, v := range req {
		if s, ok := v.(string); ok {
			got[s] = true
		}
	}
	if len(got) != 3 || !got["id"] || !got["title"] || !got["status"] {
		t.Fatalf("task required fields = %#v, want id/title/status", items["required"])
	}
}

func TestCurrentPlanTitle(t *testing.T) {
	if got := currentPlanTitle(`{"title":"  My Plan  ","tasks":[]}`); got != "My Plan" {
		t.Fatalf("title = %q", got)
	}
	if got := currentPlanTitle(`{`); got != "" {
		t.Fatalf("invalid JSON title = %q", got)
	}
	if got := currentPlanTitle(""); got != "" {
		t.Fatalf("empty title = %q", got)
	}
}

func TestPlanStateUpdate(t *testing.T) {
	s := NewPlanState(`{"title":"Old","tasks":[]}`)
	if got := s.Title(); got != "Old" {
		t.Fatalf("initial title = %q", got)
	}
	s.Update(`{"title":"New","tasks":[]}`)
	if got := s.Title(); got != "New" {
		t.Fatalf("updated title = %q", got)
	}
	s.Update("")
	if got := s.Title(); got != "" {
		t.Fatalf("cleared title = %q", got)
	}
}
