package transferui

import (
	"strings"
	"testing"

	"github.com/ilaziness/vela/internal/transfer"
)

func TestTransferDisplayName(t *testing.T) {
	up := transfer.ProgressData{TransferType: transfer.TypeUpload, LocalFile: "/tmp/a.txt", RemoteFile: "/r/a.txt"}
	if got := transferDisplayName(up); got != "a.txt" {
		t.Fatalf("upload name = %q", got)
	}
	down := transfer.ProgressData{TransferType: transfer.TypeDownload, RemoteFile: "/r/b.bin"}
	if got := transferDisplayName(down); got != "b.bin" {
		t.Fatalf("download name = %q", got)
	}
}

func TestTransferStatusText(t *testing.T) {
	active := transfer.ProgressData{TotalSize: 100, Transferred: 50, Rate: 1024}
	got := transferStatusText(active)
	if got == "" {
		t.Fatal("active transfer has empty status")
	}
	if !strings.Contains(got, "50%") {
		t.Fatalf("active status missing percent: %q", got)
	}
	if !strings.Contains(got, "/s") {
		t.Fatalf("active status missing rate: %q", got)
	}
	done := transfer.ProgressData{Done: true}
	if got := transferStatusText(done); got == "" {
		t.Fatal("done transfer has empty status")
	}
	failed := transfer.ProgressData{Done: true, Error: "boom"}
	if got := transferStatusText(failed); got != "boom" {
		t.Fatalf("failed status = %q", got)
	}
}

func TestTransferPercent(t *testing.T) {
	half := transfer.ProgressData{TotalSize: 100, Transferred: 50}
	if got := transferPercent(half); got != 0.5 {
		t.Fatalf("half percent = %v", got)
	}
	done := transfer.ProgressData{TotalSize: 100, Transferred: 100, Done: true}
	if got := transferPercent(done); got != 1 {
		t.Fatalf("done percent = %v, want 1", got)
	}
	short := transfer.ProgressData{TotalSize: 100, Transferred: 80, Done: true}
	if got := transferPercent(short); got != 0.8 {
		t.Fatalf("short percent = %v, want 0.8", got)
	}
}
