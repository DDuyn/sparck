package tests

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dduyn/sparck/internal/library"
)

func loadYAML(t *testing.T, body string) library.Config {
	t.Helper()
	p := filepath.Join(t.TempDir(), "sparck.yaml")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := library.LoadConfig(p)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestLibrarianSectionIsReadFromYAML(t *testing.T) {
	cfg := loadYAML(t, "librarian:\n  provider: openai\n  model: m\n  endpoint: http://x\n  api_key_env: E\n  api_key_ref: r\n")
	want := library.LibrarianConfig{Provider: "openai", Model: "m", Endpoint: "http://x", APIKeyEnv: "E", APIKeyRef: "r"}
	if cfg.Librarian != want {
		t.Errorf("Librarian = %+v, want %+v", cfg.Librarian, want)
	}
}

func TestWithoutLibrarianSectionThereIsNoProvider(t *testing.T) {
	cfg := loadYAML(t, "sources: []\n")
	if cfg.Librarian.Provider != "none" {
		t.Errorf("Provider = %q, want none", cfg.Librarian.Provider)
	}
}

func TestInvalidLibrarianSectionFailsToOpenNamingTheField(t *testing.T) {
	cases := map[string]struct {
		cfg   library.LibrarianConfig
		field string
	}{
		"unknown provider":   {library.LibrarianConfig{Provider: "claude", Model: "m"}, "provider"},
		"missing model":      {library.LibrarianConfig{Provider: "ollama"}, "model"},
		"missing key":        {library.LibrarianConfig{Provider: "openai", Model: "m"}, "api_key_env"},
		"empty key variable": {library.LibrarianConfig{Provider: "openai", Model: "m", APIKeyEnv: "SPARCK_UNSET_KEY"}, "api_key_env"},
		"unsaved credential": {library.LibrarianConfig{Provider: "openai", Model: "m", APIKeyRef: "nope"}, "api_key_ref"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			lib, err := library.Open(library.Config{
				Index:     library.IndexConfig{Path: filepath.Join(dir, "i.db")},
				Librarian: c.cfg,
			}, library.WithCredentialsFile(filepath.Join(dir, "credentials.json")))
			if err == nil {
				lib.Close()
				t.Fatal("Open succeeded, want an error")
			}
			if !strings.Contains(err.Error(), "librarian") || !strings.Contains(err.Error(), c.field) {
				t.Errorf("error %q does not name librarian and %q", err, c.field)
			}
		})
	}
}
