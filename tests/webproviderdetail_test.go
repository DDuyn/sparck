package tests

import (
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/dduyn/sparck/internal/library"
)

func detail(e *settingsEnv, id string) string {
	return e.do("GET", "/settings/embeddings/"+id, nil).Body.String()
}

func TestAnUnknownProviderHasNoDetailAndTheFieldsRouteIsGone(t *testing.T) {
	e := newSettingsEnv(t)
	for _, path := range []string{"/settings/embeddings/cohere", "/settings/embeddings/fields", "/settings/embeddings/fields?provider=ollama"} {
		if rec := e.do("GET", path, nil); rec.Code != http.StatusNotFound {
			t.Errorf("%s: status = %d, want 404", path, rec.Code)
		}
	}
}

func TestEveryDetailHasPrepareAndTheWayBackToTheCatalog(t *testing.T) {
	e := newSettingsEnv(t)
	for _, id := range []string{"ollama", "openai", "other", "none"} {
		if rec := e.do("GET", "/settings/embeddings/"+id, nil); rec.Code != http.StatusOK {
			t.Fatalf("%s: status = %d", id, rec.Code)
		}
		mustContain(t, detail(e, id), "Prepáralo", `href="/settings/embeddings"`, "Todos los Proveedores", "Guardar y activar")
	}
	mustContain(t, detail(e, "ollama"), "https://ollama.com/download", "ollama pull nomic-embed-text", `data-copy="ollama pull nomic-embed-text"`)
	mustContain(t, detail(e, "openai"), "https://platform.openai.com/api-keys")
}

func TestTheConnectionStepAppearsOnlyWhenTheProviderAsksForAddressOrKey(t *testing.T) {
	e := newSettingsEnv(t)
	mustNotContain(t, detail(e, "none"), "Conexión", "Modelo")
	for _, id := range []string{"ollama", "openai", "other"} {
		mustContain(t, detail(e, id), "<h2>Conexión</h2>", "<h2>Modelo</h2>")
	}
}

func TestTheAddressIsFoldedWithADefaultAndOpenWhenRequired(t *testing.T) {
	e := newSettingsEnv(t)
	ollama := detail(e, "ollama")
	mustContain(t, ollama, `name="endpoint"`, "tu propio equipo", "http://localhost:11434")
	mustNotContain(t, ollama, `<details class="adv" open><summary>Dirección`)
	other := detail(e, "other")
	mustContain(t, other, `<details class="adv" open><summary>Dirección`, "http://localhost:1234/v1", "LM Studio")
}

func TestAFoldOpensOnlyWithANonDefaultValueOrAnError(t *testing.T) {
	e := newSettingsEnv(t)
	api := ollamaAPI(t)
	// An empty saved address (not the default one) opens it.
	e.do("POST", "/settings/embeddings", url.Values{"provider": {"ollama"}, "endpoint": {""}, "model": {"m"}})
	mustContain(t, detail(e, "ollama"), `<details class="adv" open><summary>Dirección`)
	// A saved non-default address opens it on the next visit.
	if rec := e.do("POST", "/settings/embeddings", url.Values{"provider": {"ollama"}, "endpoint": {api.URL}, "model": {"m"}}); rec.Code != http.StatusOK {
		t.Fatalf("save: %d", rec.Code)
	}
	mustContain(t, detail(e, "ollama"), `<details class="adv" open><summary>Dirección`)
	// The environment variable is folded in every Provider that asks for a key, until it has a value or an error.
	mustContain(t, detail(e, "openai"), `<details class="adv"><summary>Prefiero una variable de entorno`)
	mustContain(t, detail(e, "other"), `<details class="adv"><summary>Prefiero una variable de entorno`)
	rec := e.do("POST", "/settings/embeddings", url.Values{"provider": {"openai"}, "model": {"m"}})
	mustContain(t, rec.Body.String(), `<details class="adv" open><summary>Prefiero una variable de entorno`)
}

func TestTheModelStepProposesTheRecommendedModelAndLetsTypeAnother(t *testing.T) {
	e := newSettingsEnv(t)
	body := detail(e, "ollama")
	mustContain(t, body, `name="model" value="nomic-embed-text"`, "Recomendado: <strong>nomic-embed-text</strong>")
	mustContain(t, detail(e, "openai"), "text-embedding-3-small")
}

func TestTestingTheConnectionIsOptionalAndNeverBlocksSaving(t *testing.T) {
	e := newSettingsEnv(t)
	body := detail(e, "ollama")
	mustContain(t, body, "Probar conexión", "Opcional", `hx-post="/settings/embeddings/test"`)
	api := ollamaAPI(t)
	api.Close() // the connection test would fail
	rec := e.do("POST", "/settings/embeddings", url.Values{"provider": {"ollama"}, "endpoint": {api.URL}, "model": {"m"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("saving must not depend on the test: %d", rec.Code)
	}
}

func TestSavingPaintsTheDetailActivatedWithTheWayBackAndRefreshesTheStatus(t *testing.T) {
	api := ollamaAPI(t)
	e := newSettingsEnv(t)
	rec := e.do("POST", "/settings/embeddings", url.Values{"provider": {"ollama"}, "endpoint": {api.URL}, "model": {"nomic"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("HX-Trigger"); got != "sparck:refresh-status" {
		t.Errorf("HX-Trigger = %q", got)
	}
	mustContain(t, rec.Body.String(), "Activado", `id="embedding-progress"`, `href="/settings">Volver a Ajustes`, "<h1>Ollama</h1>")
}

func TestAFailedSaveRepaintsTheDetailWithEachErrorNextToItsField(t *testing.T) {
	e := newSettingsEnv(t)
	rec := e.do("POST", "/settings/embeddings", url.Values{"provider": {"other"}, "model": {""}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", rec.Code)
	}
	body := rec.Body.String()
	mustContain(t, body, "<h1>Otro compatible con OpenAI</h1>", `data-field="endpoint"`, `data-field="model"`)
	mustNotContain(t, body, "Activado")
	if i, j := strings.Index(body, `name="endpoint"`), strings.Index(body, `data-field="endpoint"`); j < i {
		t.Error("the address error must come after its field")
	}
}

func TestTextOnlyCanBeChosenExplicitly(t *testing.T) {
	e := newSettingsEnv(t)
	api := ollamaAPI(t)
	e.do("POST", "/settings/embeddings", url.Values{"provider": {"ollama"}, "endpoint": {api.URL}, "model": {"m"}})
	rec := e.do("POST", "/settings/embeddings", url.Values{"provider": {"none"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	raw, err := os.ReadFile(e.cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := library.LoadConfig(e.cfgPath)
	if err != nil || cfg.Embeddings.Provider != "none" {
		t.Errorf("saved = %+v (%v)\n%s", cfg.Embeddings, err, raw)
	}
}

func TestSettingsShowsASummaryCardInsteadOfTheProviderDropdown(t *testing.T) {
	e := newSettingsEnv(t)
	body := e.do("GET", "/settings", nil).Body.String()
	mustNotContain(t, body, `<select name="provider"`, "/settings/embeddings/fields")
	mustContain(t, body, "Solo texto", `href="#i-text"`, `href="/settings/embeddings">Cambiar`)
	api := ollamaAPI(t)
	e.do("POST", "/settings/embeddings", url.Values{"provider": {"ollama"}, "endpoint": {api.URL}, "model": {"m"}})
	mustContain(t, e.do("GET", "/settings", nil).Body.String(), "Ollama", `href="#b-ollama"`)
}

func TestNoProviderPageEchoesTheSavedKeyOrTheProviderError(t *testing.T) {
	const key = "sk-secret-key-LEAK-4321"
	const echo = "bad request from Bearer " + key
	e := newSettingsEnv(t)
	if rec := e.do("POST", "/settings/embeddings", url.Values{"provider": {"openai"}, "model": {"m"}, "api_key": {key}}); rec.Code != http.StatusOK {
		t.Fatalf("save: %d", rec.Code)
	}
	for _, p := range []string{"/settings", "/settings/embeddings", "/settings/embeddings/openai"} {
		mustNotContain(t, e.do("GET", p, nil).Body.String(), key, echo)
	}
	rec := e.do("POST", "/settings/embeddings", url.Values{"provider": {"openai"}, "model": {"m"}, "api_key": {key}})
	mustNotContain(t, rec.Body.String(), key)
}
