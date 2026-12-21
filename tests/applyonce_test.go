package tests

import (
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/dduyn/sparck/internal/library"
)

func TestAValidSaveResolvesAndValidatesTheKeyVariableOnlyOnce(t *testing.T) {
	api := openaiAPI(t)
	base := t.TempDir()
	var lookups atomic.Int32
	getenv := func(name string) string {
		if name == "ONCE_KEY" {
			return "key-" + string(rune('0'+lookups.Add(1)))
		}
		return ""
	}
	lib, err := library.Open(library.Config{Index: library.IndexConfig{Path: filepath.Join(base, "i.db")}},
		library.WithCredentialsFile(filepath.Join(base, "creds.json")), library.WithEnv(getenv))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lib.Close() })

	cfg := lib.Config()
	cfg.Embeddings = library.EmbeddingsConfig{Provider: "openai", Endpoint: api.URL, Model: "m", APIKeyEnv: "ONCE_KEY", BatchSize: 32}
	if _, err := lib.Apply(t.Context(), cfg, library.ApplyOptions{ConfigPath: filepath.Join(base, "cfg", "sparck.yaml")}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if n := lookups.Load(); n != 1 {
		t.Errorf("the key variable was read %d times, want 1", n)
	}
}

func TestAnInvalidSaveAnswers422WithFieldErrorsAndWritesNeitherYAMLNorCredential(t *testing.T) {
	e := newSettingsEnv(t)
	rec := e.do("POST", "/settings/embeddings", url.Values{
		"provider": {"openai"}, "model": {""}, "api_key": {"sk-typed-secret"},
	})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422: %s", rec.Code, rec.Body.String())
	}
	mustContain(t, rec.Body.String(), "Indica el modelo.")
	if _, err := os.Stat(e.cfgPath); !os.IsNotExist(err) {
		t.Errorf("the YAML must not be written, stat err = %v", err)
	}
	if _, err := os.Stat(e.creds); !os.IsNotExist(err) {
		t.Errorf("the credential must not be written, stat err = %v", err)
	}
}

// applyingFailsEnv returns an environment whose Apply fails after validating:
// switching the Provider off drops the vectors, and that is broken.
func applyingFailsEnv(t *testing.T) (e *settingsEnv, before []byte, off library.Config) {
	t.Helper()
	api := ollamaAPI(t)
	e = newSettingsEnv(t, library.SourceConfig{Name: "kit", Path: mustAbs(t, filepath.Join("testdata", "speckit"))})
	cfg := e.lib.Config()
	cfg.Embeddings = library.EmbeddingsConfig{Provider: "ollama", Endpoint: api.URL, Model: "nomic", BatchSize: 32}
	if _, err := e.lib.Apply(t.Context(), cfg, library.ApplyOptions{ConfigPath: e.cfgPath}); err != nil {
		t.Fatal(err)
	}
	mustIndex(t, e.lib)
	waitEmbeddings(t, e.lib)
	before, err := os.ReadFile(e.cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	breakVectorDeletes(t, e.lib.Config().Index.Path)
	off = e.lib.Config()
	off.Embeddings = library.EmbeddingsConfig{Provider: "none"}
	return e, before, off
}

func TestWhenApplyingFailsTheNewCredentialStaysSavedAndTheYAMLDoesNotChange(t *testing.T) {
	e, before, off := applyingFailsEnv(t)
	_, err := e.lib.Apply(t.Context(), off, library.ApplyOptions{
		ConfigPath: e.cfgPath, CredentialName: "embeddings", CredentialValue: "sk-new-secret",
	})
	if err == nil || errors.Is(err, library.ErrConfigNotSaved) {
		t.Fatalf("Apply error = %v, want an apply failure", err)
	}
	after, _ := os.ReadFile(e.cfgPath)
	if string(after) != string(before) {
		t.Errorf("the YAML changed:\n%s\n---\n%s", before, after)
	}
	if !e.lib.HasCredential("embeddings") {
		t.Error("the new credential should stay saved")
	}
}

func TestWhenApplyingFailsTheSaveAnswers422WithAGeneralNotice(t *testing.T) {
	e, _, _ := applyingFailsEnv(t)
	rec := e.do("POST", "/settings/embeddings", url.Values{"provider": {"none"}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422: %s", rec.Code, rec.Body.String())
	}
	mustContain(t, rec.Body.String(), "el archivo de configuración no ha cambiado")
}

func mustAbs(t *testing.T, p string) string {
	t.Helper()
	a, err := filepath.Abs(p)
	if err != nil {
		t.Fatal(err)
	}
	return a
}
