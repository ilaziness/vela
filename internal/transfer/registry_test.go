package transfer

import (
	"errors"
	"testing"
	"time"
)

func TestTrackerStopIdempotent(t *testing.T) {
	var n int
	r := NewRegistry(func(ProgressData) { n++ })
	tr, err := r.New("sess", TypeUpload, "local", "remote", 100)
	if err != nil {
		t.Fatal(err)
	}
	tr.Stop(nil)
	tr.Stop(nil)
	if n < 2 {
		t.Fatalf("expected at least create+done events, got %d", n)
	}
}

func TestTrackerBytesPerSec(t *testing.T) {
	fresh := &Tracker{transferred: 100}
	if got := fresh.bytesPerSec(); got != 0 {
		t.Fatalf("first sample = %v, want 0", got)
	}

	tr := &Tracker{
		transferred:     4096,
		lastSampleBytes: 0,
		lastSampleTime:  time.Now().Add(-time.Second),
	}
	rate := tr.bytesPerSec()
	if rate < 4000 || rate > 4200 {
		t.Fatalf("rate = %v, want about 4096 B/s", rate)
	}
	if again := tr.bytesPerSec(); again != 0 {
		t.Fatalf("idle rate = %v, want 0", again)
	}
}

func TestNewWithRejectsDuplicateActiveID(t *testing.T) {
	r := NewRegistry(nil)
	tr, err := r.NewWith("sess", TypeUpload, "a", "b", 10, NewOpts{ID: "same"})
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Stop(nil)
	if _, err := r.NewWith("sess", TypeUpload, "c", "d", 10, NewOpts{ID: "same"}); err == nil {
		t.Fatal("expected duplicate active id error")
	}
	if !r.HasActive("same") {
		t.Fatal("expected HasActive")
	}
}

func TestTrackerStopRecordsErrorAndWait(t *testing.T) {
	r := NewRegistry(nil)
	tr, err := r.New("sess", TypeDownload, "local", "remote", 10)
	if err != nil {
		t.Fatal(err)
	}
	want := errors.New("download failed")
	tr.Stop(want)
	if got := tr.Wait(); got == nil || got.Error() != want.Error() {
		t.Fatalf("Wait()=%v, want %v", got, want)
	}
}

func TestTrackerDropsProgressAfterDone(t *testing.T) {
	var events []bool
	r := NewRegistry(func(p ProgressData) { events = append(events, p.Done) })
	tr := &Tracker{reg: r}

	tr.emitProgress(false, nil)
	tr.emitProgress(true, nil)
	tr.emitProgress(false, nil)

	if len(events) != 2 || events[0] || !events[1] {
		t.Fatalf("events = %v, want [false true]", events)
	}
}
