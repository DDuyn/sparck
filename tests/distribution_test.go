package tests

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DDuyn-ENC/library/internal/library"
)

func TestExampleConfigIndexesThisRepoAndClassifiesTicketsAndADRs(t *testing.T) {
	cfg, err := library.LoadConfig(filepath.Join("..", "library.example.yaml"))
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if len(cfg.Sources) == 0 || filepath.Clean(cfg.Sources[0].Path) != filepath.Clean("..") {
		t.Fatalf("the first source must be the repo itself: %+v", cfg.Sources)
	}
	cfg.Index.Path = filepath.Join(t.TempDir(), "i.db")
	lib, err := library.Open(cfg)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer lib.Close()
	mustIndex(t, lib)

	name := cfg.Sources[0].Name
	for path, want := range map[string]string{
		"docs/adr/0001-arquitectura-modulos-profundos.md":                "adr",
		".scratch/mvp-index/issues/01-tracer-bullet-index-search-cli.md": "ticket",
	} {
		d, err := lib.Doc(t.Context(), name, path)
		if err != nil {
			t.Fatalf("Doc(%s): %v", path, err)
		}
		if d.Type != want {
			t.Errorf("%s: type = %q, want %q", path, d.Type, want)
		}
	}
}

func TestReadmeCoversInstallConfigProvidersAndCLI(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	readme := string(data)
	for _, want := range []string{"go install", "library.example.yaml", "ollama", "openai", "api_key_env", "library serve", "library index", "library search"} {
		if !strings.Contains(readme, want) {
			t.Errorf("README does not mention %q", want)
		}
	}
}
