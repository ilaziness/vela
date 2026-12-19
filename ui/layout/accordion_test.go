package layout

import "testing"

func TestAccordionBodyHeight(t *testing.T) {
	// An unknown body starts at 1px so it still arranges and measures.
	if got := accordionBodyHeight(0, 0.5); got != 1 {
		t.Fatalf("unmeasured height = %.1f, want 1", got)
	}
	if got := accordionBodyHeight(40, 0); got != 1 {
		t.Fatalf("closed height = %.1f, want 1", got)
	}
	if got := accordionBodyHeight(40, 0.5); got != 20 {
		t.Fatalf("half height = %.1f, want 20", got)
	}
	if got := accordionBodyHeight(40, 1); got != 40 {
		t.Fatalf("open height = %.1f, want 40", got)
	}
}
