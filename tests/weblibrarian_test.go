package tests

import (
	"net/http"
	"net/url"
	"os"
	"testing"

	"github.com/dduyn/sparck/internal/library"
)

func librarianDetail(e *settingsEnv, id string) string {
	return e.do("GET", "/settings/librarian/"+id, nil).Body.String()
}

func TestSettingsShowsTheLibrarianAndLinksToItsCatalog(t *testing.T) {
	e := newSettingsEnv(t)
	body := e.do("GET", "/settings", nil).Body.String()
	mustContain(t, body, "<h2>Bibliotecario</h2>", `href="/settings/librarian">Cambiar`, "Ninguno")
}

func TestTheLibrarianCatalogOffersTheFourChoicesWithOllamaRecommended(t *testing.T) {
	e := newSettingsEnv(t)
	body := e.do("GET", "/settings/librarian", nil).Body.String()
	mustContain(t, body, "Recomendado", `href="/settings/librarian/ollama"`, `href="/settings/librarian/openai"`,
		`href="/settings/librarian/other"`, `href="/settings/librarian/none"`, "Ninguno", `href="/settings"`)
	mustNotContain(t, body, "Solo texto", "embeddings/")
}

func TestAnUnknownLibrarianProviderIsNotFound(t *testing.T) {
	e := newSettingsEnv(t)
	if rec := e.do("GET", "/settings/librarian/cohere", nil); rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestTheLibrarianDetailHasItsOwnTextsModelAndExamples(t *testing.T) {
	e := newSettingsEnv(t)
	ollama := librarianDetail(e, "ollama")
	mustContain(t, ollama, "Prepáralo", "<h2>Conexión</h2>", "<h2>Modelo</h2>", `action="/settings/librarian"`,
		`hx-post="/settings/librarian/check"`, "ollama pull granite4.2:3b", `data-copy="ollama pull granite4.2:3b"`,
		`name="model" value="granite4.2:3b"`, "Recomendado: <strong>granite4.2:3b</strong>", `href="/settings/librarian"`)
	mustNotContain(t, ollama, "embedding", "nomic", "Probar conexión")
	other := librarianDetail(e, "other")
	mustContain(t, other, "llama.cpp", "http://localhost:1234/v1")
	mustNotContain(t, other, "embedding")
	openai := librarianDetail(e, "openai")
	mustContain(t, openai, `name="api_key"`)
	mustNotContain(t, openai, "embedding")
}

func librarianForm(provider, endpoint, model string) url.Values {
	return url.Values{"provider": {provider}, "endpoint": {endpoint}, "model": {model}}
}

func savedConfig(t *testing.T, path string) library.Config {
	t.Helper()
	cfg, err := library.LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestSavingTheLibrarianAppliesItWithoutRestartingAndWritesTheYAML(t *testing.T) {
	api := newChatAPI(t, "unused")
	e := newSettingsEnv(t)
	rec := e.do("POST", "/settings/librarian", librarianForm("ollama", api.URL, "granite-test"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	mustContain(t, rec.Body.String(), "Activado", "granite-test", `href="/settings">Volver a Ajustes`)
	mustNotContain(t, rec.Body.String(), "embedding")
	if got := e.lib.Librarian(); got.Provider != "ollama" || got.Model != "granite-test" {
		t.Errorf("running librarian = %+v", got)
	}
	if got := savedConfig(t, e.cfgPath).Librarian; got.Provider != "ollama" || got.Endpoint != api.URL || got.Model != "granite-test" {
		t.Errorf("saved = %+v", got)
	}
	mustContain(t, e.do("GET", "/settings", nil).Body.String(), "Modelo <code>granite-test</code>", "Ollama")
}

func TestAFailedLibrarianSaveShowsEachErrorNextToItsFieldAndWritesNothing(t *testing.T) {
	e := newSettingsEnv(t)
	rec := e.do("POST", "/settings/librarian", librarianForm("other", "", ""))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", rec.Code)
	}
	mustContain(t, rec.Body.String(), "<h1>Otro compatible con OpenAI</h1>", `data-field="endpoint"`, `data-field="model"`)
	rec = e.do("POST", "/settings/librarian", url.Values{"provider": {"openai"}, "model": {"m"}})
	mustContain(t, rec.Body.String(), `data-field="key" data-code="required"`)
	rec = e.do("POST", "/settings/librarian", url.Values{"provider": {"cohere"}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown provider: status = %d, want 422", rec.Code)
	}
	mustContain(t, rec.Body.String(), `data-field="provider"`, `href="/settings/librarian/ollama"`)
	if _, err := os.Stat(e.cfgPath); !os.IsNotExist(err) {
		t.Errorf("nothing may be written, stat err = %v", err)
	}
	if got := e.lib.Librarian().Provider; got != "none" {
		t.Errorf("running librarian = %q", got)
	}
}

func TestSavingTheLibrarianOrTheEmbeddingsLeavesTheOtherAlone(t *testing.T) {
	embeddings := ollamaAPI(t)
	chat := newChatAPI(t, "unused")
	dir := docsDir(t, map[string]string{"a.md": "# A\n\nbody\n"})
	e := newSettingsEnv(t, library.SourceConfig{Name: "docs", Path: dir})
	mustIndex(t, e.lib)
	e.do("POST", "/settings/embeddings", librarianForm("ollama", embeddings.URL, "nomic"))
	waitEmbeddings(t, e.lib)
	before := status(t, e.lib).Embeddings
	calls, _, _ := embeddings.requests()

	e.do("POST", "/settings/librarian", librarianForm("ollama", chat.URL, "granite-test"))
	waitEmbeddings(t, e.lib)
	after, _, _ := embeddings.requests()
	if got := status(t, e.lib).Embeddings; got != before || len(after) != len(calls) {
		t.Errorf("vectors were touched: %+v -> %+v (%d -> %d requests)", before, got, len(calls), len(after))
	}
	if got := savedConfig(t, e.cfgPath).Embeddings; got.Endpoint != embeddings.URL || got.Model != "nomic" {
		t.Errorf("embeddings = %+v", got)
	}

	e.do("POST", "/settings/embeddings", url.Values{"provider": {"none"}})
	if got := savedConfig(t, e.cfgPath).Librarian; got.Endpoint != chat.URL || got.Model != "granite-test" {
		t.Errorf("librarian = %+v", got)
	}
}

func TestTheLibrarianKeyHasItsOwnCredentialAndNoResponseContainsIt(t *testing.T) {
	const embeddingsKey, key = "sk-embeddings-key-1111", "sk-librarian-key-9999"
	e := newSettingsEnv(t)
	form := url.Values{"provider": {"openai"}, "model": {"m"}, "api_key": {embeddingsKey}}
	e.do("POST", "/settings/embeddings", form)
	form.Set("api_key", key)
	rec := e.do("POST", "/settings/librarian", form)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	creds, err := os.ReadFile(e.creds)
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, string(creds), `"openai": "`+embeddingsKey+`"`, `"librarian-openai": "`+key+`"`)
	if got := savedConfig(t, e.cfgPath).Librarian.APIKeyRef; got != "librarian-openai" {
		t.Errorf("api_key_ref = %q", got)
	}
	raw, _ := os.ReadFile(e.cfgPath)
	mustNotContain(t, string(raw), key)
	for _, p := range []string{"/settings", "/settings/librarian", "/settings/librarian/openai"} {
		mustNotContain(t, e.do("GET", p, nil).Body.String(), key, embeddingsKey)
	}
	mustNotContain(t, rec.Body.String(), key)
	mustContain(t, librarianDetail(e, "openai"), "termina en «9999»")
	// A blank key keeps the saved one.
	form.Set("api_key", "")
	if rec := e.do("POST", "/settings/librarian", form); rec.Code != http.StatusOK {
		t.Fatalf("blank key: status = %d", rec.Code)
	}
}
