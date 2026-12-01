package session

import (
	"testing"
	"time"
)

func TestTimeXAxisTicksEvery30s(t *testing.T) {
	a := timeXAxis(nil)
	t0 := time.Date(2026, 12, 1, 16, 46, 7, 0, time.Local)
	t1 := t0.Add(2 * time.Minute)
	a.SetRange(float64(t0.Unix()), float64(t1.Unix()))
	ticks := a.Ticks(0, 300)
	if len(ticks) < 3 {
		t.Fatalf("got %d ticks, want at least 3 on a 2-minute window", len(ticks))
	}
	for i, tk := range ticks {
		tm := time.Unix(int64(tk.Value), 0)
		if sec := tm.Second(); sec != 0 && sec != 30 {
			t.Errorf("tick %d not on 30s: %s", i, tm.Format("15:04:05"))
		}
		if tk.Label != tm.Format("15:04:05") {
			t.Errorf("tick %d label %q, want %s", i, tk.Label, tm.Format("15:04:05"))
		}
		if i > 0 && ticks[i].Value-ticks[i-1].Value != float64(perfXTickEvery) {
			t.Errorf("spacing %v, want %d", ticks[i].Value-ticks[i-1].Value, perfXTickEvery)
		}
	}
}
