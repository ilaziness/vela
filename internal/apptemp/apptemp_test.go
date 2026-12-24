package apptemp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// isolateTempRoot points os.TempDir at a test dir so the real app temp
// tree is never touched.
func isolateTempRoot(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	t.Setenv("TEMP", base)
	t.Setenv("TMP", base)
	t.Setenv("TMPDIR", base)
	return filepath.Join(base, rootName)
}

func TestDirAndCleanup(t *testing.T) {
	root := isolateTempRoot(t)
	if Root() != root {
		t.Fatalf("Root() = %q, want %q", Root(), root)
	}
	dir, err := Dir()
	if err != nil {
		t.Fatalf("Dir: %v", err)
	}
	if filepath.Dir(dir) != root || !strings.HasPrefix(filepath.Base(dir), runPrefix) {
		t.Fatalf("Dir() = %q, want a %s* dir under %q", dir, runPrefix, root)
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		t.Fatalf("run dir not created: %v", err)
	}
	if err := Cleanup(); err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("run dir survived Cleanup: %v", err)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatalf("empty root survived Cleanup: %v", err)
	}
}

func TestCleanupKeepsLiveRunsAndYoungEntries(t *testing.T) {
	root := isolateTempRoot(t)
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	own, err := Dir()
	if err != nil {
		t.Fatalf("Dir: %v", err)
	}
	dead := filepath.Join(root, runPrefix+"1073741823")
	if err := os.MkdirAll(dead, 0o700); err != nil {
		t.Fatal(err)
	}
	update, err := os.MkdirTemp(root, "update-")
	if err != nil {
		t.Fatal(err)
	}

	CleanupStale()

	if _, err := os.Stat(dead); !os.IsNotExist(err) {
		t.Fatalf("dead run dir survived CleanupStale: %v", err)
	}
	if _, err := os.Stat(own); err != nil {
		t.Fatalf("own run dir removed by CleanupStale: %v", err)
	}
	if _, err := os.Stat(update); err != nil {
		t.Fatalf("fresh entry removed by CleanupStale: %v", err)
	}
}

func TestCleanupStaleDropsOldEntries(t *testing.T) {
	root := isolateTempRoot(t)
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(root, "update-old")
	if err := os.MkdirAll(old, 0o700); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-staleAge - time.Hour)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}

	CleanupStale()

	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("stale entry survived CleanupStale: %v", err)
	}
}

// TestCleanupKeepsSharedDir ensures Cleanup() (exit cleanup for this run)
// does not remove a shared update-download dir that lives directly under
// the root (outside this run's run-<pid>). The updater helper still holds
// it; the next startup's CleanupStale recovers it if the helper never ran.
func TestCleanupKeepsSharedDir(t *testing.T) {
	root := isolateTempRoot(t)
	if _, err := Dir(); err != nil {
		t.Fatalf("Dir: %v", err)
	}
	shared := filepath.Join(root, "update-abc123")
	if err := os.MkdirAll(shared, 0o700); err != nil {
		t.Fatal(err)
	}

	if err := Cleanup(); err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	if _, err := os.Stat(shared); err != nil {
		t.Fatalf("shared update dir removed by Cleanup: %v", err)
	}
	// Root must be preserved too because a shared entry still lives there.
	if _, err := os.Stat(root); err != nil {
		t.Fatalf("root removed while shared dir still exists: %v", err)
	}
}
