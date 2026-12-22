package tests

import (
	"net/http"
	"testing"

	"github.com/dduyn/sparck/internal/library"
)

func TestStepThreeShowsTheLibrarianCatalogInsideTheWelcome(t *testing.T) {
	e := newSettingsEnv(t, library.SourceConfig{Name: "docs", Path: docsDir(t, map[string]string{"a.md": "# A\n"})})
	rec := e.do("GET", "/welcome/librarian", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; step 3 must not redirect even with Sources", rec.Code)
	}
	body := rec.Body.String()
	mustContain(t, body, "Paso 3 de 3 · Bibliotecario", "respuesta", `href="/">Saltar por ahora`,
		`href="/welcome/librarian/ollama"`, `href="/welcome/librarian/openai"`, `href="/welcome/librarian/other"`,
		`href="/welcome/librarian/none"`)
	mustNotContain(t, body, `href="/settings/librarian`, "Volver a Ajustes", "Paso 2")
}

func TestStepThreeDetailIsTheSettingsDetailAndUnknownIdsAre404(t *testing.T) {
	e := newSettingsEnv(t)
	rec := e.do("GET", "/welcome/librarian/ollama", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	mustContain(t, rec.Body.String(), "Prepáralo", "ollama pull granite4.2:3b", `href="/welcome/librarian"`,
		`action="/settings/librarian"`, `name="context" value="welcome"`)
	if rec := e.do("GET", "/welcome/librarian/cohere", nil); rec.Code != http.StatusNotFound {
		t.Errorf("unknown id: status = %d, want 404", rec.Code)
	}
}
