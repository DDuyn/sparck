package tests

import (
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/dduyn/sparck/internal/library"
)

func TestSavingAnEnvKeyThatIsEmptyWritesNothing(t *testing.T) {
	t.Setenv("EMPTY_KEY_VAR", "")
	oa := openaiAPI(t)
	e := newSettingsEnv(t)

	rec := e.do("POST", "/settings/embeddings", url.Values{
		"provider": {"other"}, "endpoint": {oa.URL}, "model": {"local"}, "api_key_env": {"EMPTY_KEY_VAR"},
	})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422: %s", rec.Code, rec.Body.String())
	}
	mustContain(t, rec.Body.String(), "EMPTY_KEY_VAR")
	if _, err := os.Stat(e.cfgPath); !os.IsNotExist(err) {
		t.Fatalf("the YAML must not be written, stat err = %v", err)
	}
}

func TestApplyFailingLeavesTheConfigFileUntouched(t *testing.T) {
	t.Setenv("EMPTY_KEY_VAR", "")
	e := newSettingsEnv(t)
	cfg := e.lib.Config()
	cfg.Embeddings = library.EmbeddingsConfig{Provider: "openai", Endpoint: "http://127.0.0.1:1", Model: "m", APIKeyEnv: "EMPTY_KEY_VAR", BatchSize: 32}
	_, err := e.lib.Apply(t.Context(), cfg, library.ApplyOptions{ConfigPath: e.cfgPath})
	var ee *library.EmbeddingsError
	if !errors.As(err, &ee) || ee.Field != "key" {
		t.Fatalf("err = %v, want *EmbeddingsError on field key", err)
	}
	if _, statErr := os.Stat(e.cfgPath); !os.IsNotExist(statErr) {
		t.Errorf("the YAML must not be written, stat err = %v", statErr)
	}
}

func TestAppliedButUnwritableConfigSaysSoInsteadOfAGeneric500(t *testing.T) {
	api := ollamaAPI(t)
	e := newSettingsEnv(t)
	// The config folder is a file: the YAML cannot be written.
	if err := os.WriteFile(filepath.Dir(e.cfgPath), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	rec := e.do("POST", "/settings/embeddings", url.Values{"provider": {"ollama"}, "endpoint": {api.URL}, "model": {"nomic-embed-text"}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422: %s", rec.Code, rec.Body.String())
	}
	mustContain(t, rec.Body.String(), "se ha aplicado, pero no se pudo guardar")
	mustNotContain(t, rec.Body.String(), "no se ha guardado nada")
}

func TestSourcesThatCannotBeWrittenGetAClearMessageNotAGeneric500(t *testing.T) {
	dir := docsDir(t, map[string]string{"a.md": "# A\n"})
	for _, page := range []string{"/settings", "/welcome"} {
		t.Run(page, func(t *testing.T) {
			e := newSettingsEnv(t)
			if err := os.WriteFile(filepath.Dir(e.cfgPath), []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
			rec := e.do("POST", page, url.Values{"name": {"p"}, "path": {dir}, "include": {""}, "exclude": {""}})
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422: %s", rec.Code, rec.Body.String())
			}
			mustContain(t, rec.Body.String(), "se ha aplicado, pero no se pudo guardar")
		})
	}
}
