package tests

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/dduyn/sparck/internal/library"
)

func sampleConfig(t *testing.T, base string) library.Config {
	t.Helper()
	docs := filepath.Join(base, "docs")
	if err := os.MkdirAll(docs, 0o755); err != nil {
		t.Fatal(err)
	}
	return library.Config{
		Server: library.ServerConfig{Addr: "127.0.0.1:8123"},
		Index:  library.IndexConfig{Path: filepath.Join(base, "idx", "index.db")},
		Sources: []library.SourceConfig{
			{Name: "docs", Path: docs, Include: []string{"**/*.md"}, Exclude: []string{"drafts/**"}},
		},
		Classify:   []library.ClassifyRule{{Pattern: "specs/**", Type: "spec"}},
		Embeddings: library.EmbeddingsConfig{Provider: "ollama", Model: "nomic", BatchSize: 8},
	}.WithDefaults()
}

func TestSaveConfigThenLoadGivesTheSameConfiguration(t *testing.T) {
	base := t.TempDir()
	want := sampleConfig(t, base)
	path := filepath.Join(base, "new", "folder", "sparck.yaml") // the folders do not exist yet

	if err := library.SaveConfig(path, want); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	got, err := library.LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("reloaded configuration differs\n got: %+v\nwant: %+v", got, want)
	}
}

func TestSaveConfigWithoutSourcesRoundTrips(t *testing.T) {
	base := t.TempDir()
	want := library.Config{Index: library.IndexConfig{Path: filepath.Join(base, "i.db")}}.WithDefaults()
	path := filepath.Join(base, "sparck.yaml")
	if err := library.SaveConfig(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := library.LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestSaveConfigReplacesTheFileAtomicallyAndLeavesNoTemporaries(t *testing.T) {
	base := t.TempDir()
	path := filepath.Join(base, "sparck.yaml")
	if err := os.WriteFile(path, []byte("# my notes\nsources: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := library.SaveConfig(path, sampleConfig(t, base)); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(base)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != "sparck.yaml" && e.Name() != "docs" && e.Name() != "idx" {
			t.Errorf("unexpected leftover %q next to the saved file", e.Name())
		}
	}
	cfg, err := library.LoadConfig(path)
	if err != nil || len(cfg.Sources) != 1 {
		t.Fatalf("the saved file was not written: %+v, %v", cfg, err)
	}
}

func TestSaveConfigFailureKeepsTheOriginalFile(t *testing.T) {
	base := t.TempDir()
	path := filepath.Join(base, "sparck.yaml")
	original := "sources: []\n"
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	// A file where the target's folder should be: the temporary cannot be created.
	blocked := filepath.Join(path, "sparck.yaml")
	if err := library.SaveConfig(blocked, sampleConfig(t, base)); err == nil {
		t.Fatal("SaveConfig into an impossible path: want an error")
	}
	data, _ := os.ReadFile(path)
	if string(data) != original {
		t.Errorf("the original file changed: %q", data)
	}
}

func TestConfigHasCommentsDetectsCommentsInAHandWrittenFile(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name, content string
		want          bool
	}{
		{"comment line", "# my notes\nsources: []\n", true},
		{"trailing comment", "sources: [] # none yet\n", true},
		{"hash inside a value", "sources:\n  - name: \"a#b\"\n    path: /x\n", false},
		{"no comments", "sources: []\n", false},
	}
	for _, tc := range cases {
		p := filepath.Join(dir, tc.name+".yaml")
		if err := os.WriteFile(p, []byte(tc.content), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := library.ConfigHasComments(p)
		if err != nil || got != tc.want {
			t.Errorf("%s: ConfigHasComments = %v, %v; want %v", tc.name, got, err, tc.want)
		}
	}
	if got, err := library.ConfigHasComments(filepath.Join(dir, "missing.yaml")); err != nil || got {
		t.Errorf("a missing file has no comments: %v, %v", got, err)
	}
}

func TestConfigSavedByTheApplicationHasNoComments(t *testing.T) {
	base := t.TempDir()
	path := filepath.Join(base, "sparck.yaml")
	if err := library.SaveConfig(path, sampleConfig(t, base)); err != nil {
		t.Fatal(err)
	}
	if got, err := library.ConfigHasComments(path); err != nil || got {
		t.Errorf("ConfigHasComments = %v, %v on a file the application wrote", got, err)
	}
}

func TestSaveConfigKeepsThePermissionsOfTheExistingFile(t *testing.T) {
	base := t.TempDir()
	path := filepath.Join(base, "sparck.yaml")
	if err := os.WriteFile(path, []byte("sources: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := library.SaveConfig(path, sampleConfig(t, base)); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Errorf("mode = %o, want 600 (kept from the original file)", got)
	}
}
