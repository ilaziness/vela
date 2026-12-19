package app

import "testing"

func promoteTabs() *State {
	return &State{
		Tabs: []Tab{
			{ID: "t1"},
			{ID: "t2"},
			{ID: "t3"},
			{ID: "t4"},
			{ID: "t5"},
		},
		ActiveTab: "t1",
	}
}

func tabIDs(s *State) []string {
	out := make([]string, len(s.Tabs))
	for i := range s.Tabs {
		out[i] = s.Tabs[i].ID
	}
	return out
}

func TestStatePromoteActiveTab(t *testing.T) {
	// t1..t3 fit, t4 and t5 sit in the overflow menu.
	s := promoteTabs()
	s.TabOverflowAt = 3
	s.TabBarMetrics.Available = 400
	s.TabBarMetrics.Count = len(s.Tabs)
	s.ActiveTab = "t5"

	if !s.PromoteActiveTab() {
		t.Fatal("promoting a hidden active tab reported no move")
	}
	if got := tabIDs(s); got[2] != "t5" || got[4] != "t3" {
		t.Fatalf("after promote = %v, want t5 in slot 2 and t3 in slot 4", got)
	}
}

func TestStatePromoteActiveTabNoOps(t *testing.T) {
	cases := []struct {
		name      string
		at        int
		available float32
		count     int
		active    string
	}{
		{"never laid out", 0, 0, 5, "t5"},
		{"list changed since layout", 3, 400, 4, "t5"},
		{"everything fits", 5, 400, 5, "t4"},
		{"already in the bar", 3, 400, 5, "t3"},
		{"unknown tab", 3, 400, 5, "missing"},
	}
	for _, tc := range cases {
		s := promoteTabs()
		s.TabOverflowAt = tc.at
		s.TabBarMetrics.Available = tc.available
		s.TabBarMetrics.Count = tc.count
		s.ActiveTab = tc.active
		before := tabIDs(s)
		if s.PromoteActiveTab() {
			t.Fatalf("%s: promoted %q", tc.name, tc.active)
		}
		if got := tabIDs(s); len(got) != len(before) {
			t.Fatalf("%s: tab count changed", tc.name)
		}
		for i := range before {
			if got := s.Tabs[i].ID; got != before[i] {
				t.Fatalf("%s: order changed at %d: %q, want %q", tc.name, i, got, before[i])
			}
		}
	}
}
