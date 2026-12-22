package tests

import (
	"net/http"
	"net/url"
	"os"
	"strings"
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

func librarianCheck(e *settingsEnv, form url.Values) string {
	e.t.Helper()
	rec := e.do("POST", "/settings/librarian/check", form)
	if rec.Code != http.StatusOK {
		e.t.Fatalf("check: status = %d: %s", rec.Code, rec.Body)
	}
	return rec.Body.String()
}

// primaryAndRest splits a check response where «Otros modelos» starts.
func primaryAndRest(t *testing.T, body string) (string, string) {
	t.Helper()
	primary, rest, _ := strings.Cut(body, "Otros modelos")
	return primary, rest
}

func TestCheckingTheLibrarianListsModelsWithoutOfferingEmbeddingOnesAsPrimary(t *testing.T) {
	api := ollamaWithModels(t, "nomic-embed-text:latest", "granite4.2:3b", "llama3:8b")
	e := newSettingsEnv(t)
	body := librarianCheck(e, librarianForm("ollama", api.URL, ""))
	primary, rest := primaryAndRest(t, body)
	mustContain(t, primary, "El Proveedor responde.", `value="granite4.2:3b" checked`, `value="llama3:8b"`, "recomendado")
	mustNotContain(t, primary, "nomic-embed-text")
	mustContain(t, rest, `value="nomic-embed-text:latest"`, `name="model_other"`)
}

func TestAHandTypedLibrarianModelIsTheOneSaved(t *testing.T) {
	e := newSettingsEnv(t)
	form := librarianForm("ollama", newChatAPI(t, "unused").URL, "__other")
	form.Set("model_other", "typed-model")
	e.do("POST", "/settings/librarian", form)
	if got := e.lib.Librarian().Model; got != "typed-model" {
		t.Errorf("model = %q", got)
	}
}

func TestCheckingTheLibrarianExplainsHowToGetAModelAndNeverEchoesTheKey(t *testing.T) {
	e := newSettingsEnv(t)
	only := ollamaWithModels(t, "nomic-embed-text")
	mustContain(t, librarianCheck(e, librarianForm("ollama", only.URL, "")), "ningún modelo que responda preguntas", "ollama pull granite4.2:3b")

	only.setStatus(http.StatusUnauthorized)
	form := librarianForm("other", only.URL, "")
	form.Set("api_key", "sk-librarian-key-9999")
	body := librarianCheck(e, form)
	mustContain(t, body, "El Proveedor rechaza la clave.")
	mustNotContain(t, body, "sk-librarian-key-9999", "boom")
}

func TestTheLibrarianCheckIsProtectedAndAsksByItselfWhenItCan(t *testing.T) {
	e := newSettingsEnv(t)
	rec := e.do("POST", "/settings/librarian/check", librarianForm("ollama", "", ""), "Origin", "http://evil.example")
	if rec.Code != http.StatusForbidden {
		t.Errorf("foreign origin: status = %d, want 403", rec.Code)
	}
	auto := `hx-post="/settings/librarian/check" hx-include="closest form" hx-trigger="load"`
	mustContain(t, librarianDetail(e, "ollama"), auto)
	mustNotContain(t, librarianDetail(e, "openai"), auto)
}

const sentAway = "se le enviarán trozos de tus Documentos"

func TestChoosingAProviderOutsideThisComputerWarnsThatDocumentsAreSent(t *testing.T) {
	e := newSettingsEnv(t)
	mustContain(t, librarianDetail(e, "openai"), sentAway)
	mustContain(t, librarianDetail(e, "other"), "Si la dirección no es de tu equipo, "+sentAway)
	mustNotContain(t, librarianDetail(e, "ollama"), sentAway)
	mustNotContain(t, librarianDetail(e, "none"), sentAway)
	mustNotContain(t, detail(e, "openai"), sentAway) // the embeddings pages are untouched

	for endpoint, remote := range map[string]bool{
		"http://192.168.1.20:11434": true,
		"http://gpu.example:11434":  true,
		"gpu.example:11434":         true,
		"http://localhost:11434":    false,
		"http://127.0.0.1:1234":     false,
		"http://[::1]:11434":        false,
		"http://0.0.0.0:11434":      false,
	} {
		rec := e.do("POST", "/settings/librarian", librarianForm("ollama", endpoint, "m"))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status = %d", endpoint, rec.Code)
		}
		for where, body := range map[string]string{"saved": rec.Body.String(), "detail": librarianDetail(e, "ollama")} {
			if got := strings.Contains(body, sentAway); got != remote {
				t.Errorf("%s, %s: warned = %v, want %v", endpoint, where, got, remote)
			}
		}
	}
}

func TestCheckingAnAddressOutsideThisComputerUpdatesTheWarning(t *testing.T) {
	e := newSettingsEnv(t)
	body := librarianCheck(e, librarianForm("ollama", "http://gpu.invalid:11434", ""))
	mustContain(t, body, `<div id="privacy-warning" hx-swap-oob="outerHTML">`, sentAway)
	local := librarianCheck(e, librarianForm("ollama", ollamaWithModels(t, "m").URL, ""))
	mustContain(t, local, `<div id="privacy-warning" hx-swap-oob="outerHTML">`)
	mustNotContain(t, local, sentAway)
}

func TestTheAddressFieldWarnsBeforeSavingARemoteOne(t *testing.T) {
	e := newSettingsEnv(t)
	const hint = "Si pones la de otra máquina, los trozos de tus Documentos viajarán hasta ella."
	mustContain(t, librarianDetail(e, "ollama"), hint)
	mustNotContain(t, detail(e, "ollama"), hint)
}

func TestCheckingTheLibrarianPreselectsNoModelItCannotVouchFor(t *testing.T) {
	e := newSettingsEnv(t)
	api := ollamaWithModels(t, "bge-m3", "llama3:8b")
	body := librarianCheck(e, librarianForm("ollama", api.URL, ""))
	mustContain(t, body, `value="__other" checked`)
	mustNotContain(t, body, `value="bge-m3" checked`, `value="llama3:8b" checked`)
	// The model already chosen keeps its mark.
	mustContain(t, librarianCheck(e, librarianForm("ollama", api.URL, "llama3:8b")), `value="llama3:8b" checked`)
}
