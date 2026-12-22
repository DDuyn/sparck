package tests

import (
	"net/http"
	"testing"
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
