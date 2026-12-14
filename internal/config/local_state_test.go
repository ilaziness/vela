package config

import (
	"os"
	"path/filepath"
	"testing"

	"go.uber.org/zap"
)

func TestWindowGeometryEffectiveSize(t *testing.T) {
	st := WindowGeometry{Width: 1200, Height: 800}
	w, h := st.EffectiveSize()
	if w != 1200 || h != 800 {
		t.Fatalf("got %dx%d", w, h)
	}
	st = WindowGeometry{}
	w, h = st.EffectiveSize()
	if w != DefaultWindowWidth || h != DefaultWindowHeight {
		t.Fatalf("default got %dx%d", w, h)
	}
	st = WindowGeometry{Width: 100, Height: 100}
	w, h = st.EffectiveSize()
	if w != DefaultWindowWidth || h != DefaultWindowHeight {
		t.Fatalf("too small got %dx%d", w, h)
	}
}

func TestSaveLoadLocalState(t *testing.T) {
	dir := t.TempDir()
	store := &Store{
		Config: &Config{General: GeneralConfig{UserDataDir: dir}},
		logger: zap.NewNop(),
	}
	st := WindowGeometry{Width: 1400, Height: 900, Maximised: true}
	if err := store.SaveWindow(st); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, LocalStateFileName)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("file missing: %v", err)
	}

	sub := filepath.Join(dir, "browse")
	if err := os.Mkdir(sub, 0755); err != nil {
		t.Fatal(err)
	}
	if err := store.SetLastDialogDir(sub); err != nil {
		t.Fatal(err)
	}
	if err := store.SetLastSftpLocalDir(sub); err != nil {
		t.Fatal(err)
	}

	store2 := &Store{
		Config: &Config{General: GeneralConfig{UserDataDir: dir}},
		logger: zap.NewNop(),
	}
	store2.LoadLocalState()
	got := store2.Window()
	if got.Width != 1400 || got.Height != 900 || !got.Maximised {
		t.Fatalf("window got %+v", got)
	}
	if store2.LastDialogDir() != sub {
		t.Fatalf("dialog dir got %q", store2.LastDialogDir())
	}
	if store2.LastSftpLocalDir() != sub {
		t.Fatalf("sftp dir got %q", store2.LastSftpLocalDir())
	}
}

func TestAgentModeRoundTrip(t *testing.T) {
	dir := t.TempDir()
	store := &Store{
		Config: &Config{General: GeneralConfig{UserDataDir: dir}},
		logger: zap.NewNop(),
	}
	if got := store.AgentMode(); got != "ask" {
		t.Fatalf("default mode = %q, want ask", got)
	}
	if err := store.SetAgentMode("agent"); err != nil {
		t.Fatal(err)
	}
	store2 := &Store{
		Config: &Config{General: GeneralConfig{UserDataDir: dir}},
		logger: zap.NewNop(),
	}
	store2.LoadLocalState()
	if got := store2.AgentMode(); got != "agent" {
		t.Fatalf("saved agent restored as %q", got)
	}
	if err := store.SetAgentMode("nope"); err != nil {
		t.Fatal(err)
	}
	store2.LoadLocalState()
	if got := store2.AgentMode(); got != "ask" {
		t.Fatalf("unknown mode persisted as %q, want ask", got)
	}
	if err := store.SetAgentMode("AGENT"); err != nil {
		t.Fatal(err)
	}
	store2.LoadLocalState()
	if got := store2.AgentMode(); got != "agent" {
		t.Fatalf("mode = %q, want agent", got)
	}
	if err := store.SaveWindow(WindowGeometry{Width: 1000, Height: 800}); err != nil {
		t.Fatal(err)
	}
	store2.LoadLocalState()
	if got := store2.AgentMode(); got != "agent" {
		t.Fatalf("window save dropped mode: %q", got)
	}
	if err := store.SetAgentMode("ASK"); err != nil {
		t.Fatal(err)
	}
	store2.LoadLocalState()
	if got := store2.AgentMode(); got != "ask" {
		t.Fatalf("ask round-trip = %q", got)
	}
}

func TestSaveWindowPreservesDirs(t *testing.T) {
	dir := t.TempDir()
	store := &Store{
		Config: &Config{General: GeneralConfig{UserDataDir: dir}},
		logger: zap.NewNop(),
	}
	sub := filepath.Join(dir, "keep")
	if err := os.Mkdir(sub, 0755); err != nil {
		t.Fatal(err)
	}
	if err := store.SetLastDialogDir(sub); err != nil {
		t.Fatal(err)
	}
	if err := store.SetLastSftpLocalDir(sub); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveWindow(WindowGeometry{Width: 1000, Height: 800}); err != nil {
		t.Fatal(err)
	}
	if store.LastDialogDir() != sub {
		t.Fatalf("dialog lost: %q", store.LastDialogDir())
	}
	if store.LastSftpLocalDir() != sub {
		t.Fatalf("sftp lost: %q", store.LastSftpLocalDir())
	}
}

func TestSetDirsSkipInvalid(t *testing.T) {
	dir := t.TempDir()
	store := &Store{
		Config: &Config{General: GeneralConfig{UserDataDir: dir}},
		logger: zap.NewNop(),
	}
	if err := store.SetLastDialogDir(filepath.Join(dir, "missing")); err != nil {
		t.Fatal(err)
	}
	if store.LastDialogDir() != "" {
		t.Fatalf("expected empty, got %q", store.LastDialogDir())
	}
	if err := store.SetLastSftpLocalDir(filepath.Join(dir, "nope")); err != nil {
		t.Fatal(err)
	}
	if store.LastSftpLocalDir() != "" {
		t.Fatalf("expected empty sftp dir")
	}
}

func TestSaveWindowRejectsZero(t *testing.T) {
	dir := t.TempDir()
	store := &Store{
		Config: &Config{General: GeneralConfig{UserDataDir: dir}},
		logger: zap.NewNop(),
	}
	if err := store.SaveWindow(WindowGeometry{Width: 0, Height: 0}); err == nil {
		t.Fatal("expected error")
	}
}

func TestRememberDialogPath(t *testing.T) {
	dir := t.TempDir()
	store := &Store{
		Config: &Config{General: GeneralConfig{UserDataDir: dir}},
		logger: zap.NewNop(),
	}
	picked := filepath.Join(dir, "picked")
	if err := os.Mkdir(picked, 0755); err != nil {
		t.Fatal(err)
	}

	file := filepath.Join(picked, "note.txt")
	if err := os.WriteFile(file, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	store.RememberDialogPath(file)
	if got := store.LastDialogDir(); got != picked {
		t.Fatalf("file parent got %q", got)
	}

	store.RememberDialogPath(picked)
	if got := store.LastDialogDir(); got != picked {
		t.Fatalf("dir got %q", got)
	}
}
