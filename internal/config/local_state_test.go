package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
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

func TestAgentProviderIDPersistence(t *testing.T) {
	dir := t.TempDir()
	store := &Store{
		Config: &Config{General: GeneralConfig{UserDataDir: dir}},
		logger: zap.NewNop(),
	}
	if got := store.AgentProviderID(); got != "" {
		t.Fatalf("initial AgentProviderID = %q, want empty", got)
	}
	if err := store.SetAgentProviderID("prov-2"); err != nil {
		t.Fatal(err)
	}
	reloaded := &Store{
		Config: &Config{General: GeneralConfig{UserDataDir: dir}},
		logger: zap.NewNop(),
	}
	reloaded.LoadLocalState()
	if got := reloaded.AgentProviderID(); got != "prov-2" {
		t.Fatalf("reloaded AgentProviderID = %q, want prov-2", got)
	}
}

func TestAgentDockWidthPersistence(t *testing.T) {
	dir := t.TempDir()
	store := &Store{
		Config: &Config{General: GeneralConfig{UserDataDir: dir}},
		logger: zap.NewNop(),
	}
	if got := store.AgentDockWidth(); got != 0 {
		t.Fatalf("initial AgentDockWidth = %d, want 0", got)
	}
	if err := store.SetAgentDockWidth(428); err != nil {
		t.Fatal(err)
	}
	reloaded := &Store{
		Config: &Config{General: GeneralConfig{UserDataDir: dir}},
		logger: zap.NewNop(),
	}
	reloaded.LoadLocalState()
	if got := reloaded.AgentDockWidth(); got != 428 {
		t.Fatalf("reloaded AgentDockWidth = %d, want 428", got)
	}
	// A non-positive width is not a real geometry and must not overwrite.
	if err := store.SetAgentDockWidth(0); err != nil {
		t.Fatal(err)
	}
	reloaded.LoadLocalState()
	if got := reloaded.AgentDockWidth(); got != 428 {
		t.Fatalf("zero overwrote AgentDockWidth = %d, want 428", got)
	}
}

func TestLegacyAIConfigMigrationRemovesOldFormatKeys(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, FileName)
	legacy := `[ai]
enabled = true
provider = "openai"
model = "gpt-4o"
api_key_encrypted = "cipher-abc"
endpoint = "https://api.openai.com/v1"
temperature = 0.5
max_tokens = 4096
`
	if err := os.WriteFile(cfgPath, []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := Default()
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := toml.Unmarshal(data, cfg); err != nil {
		t.Fatal(err)
	}
	if !cfg.AI.Normalize() {
		t.Fatal("expected legacy AI config migration")
	}
	store := &Store{
		Config:         cfg,
		userConfigFile: cfgPath,
		logger:         zap.NewNop(),
	}
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(saved)
	if !strings.Contains(text, "[[ai.providers]]") || !strings.Contains(text, "gpt-4o") || !strings.Contains(text, "cipher-abc") {
		t.Fatalf("expected migrated [[ai.providers]] with preserved data, got:\n%s", text)
	}
	_, afterAI, _ := strings.Cut(text, "\n[ai]\n")
	aiSection, _, _ := strings.Cut(afterAI, "\n[")
	for _, oldLine := range []string{"provider =", "model =", "api_key_encrypted =", "endpoint ="} {
		if strings.Contains(aiSection, oldLine) {
			t.Fatalf("legacy field %q still present in [ai]:\n%s", oldLine, aiSection)
		}
	}
}
