package tests

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/dduyn/sparck/internal/library"
)

func TestSavingTheWelcomeLeadsToStepTwo(t *testing.T) {
	dir := docsDir(t, map[string]string{"a.md": "# A\n"})
	e := newSettingsEnv(t)
	rec := e.do("POST", "/welcome", url.Values{"path": {dir}, "name": {""}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/welcome/embeddings" {
		t.Fatalf("status %d, Location %q; want 303 to /welcome/embeddings", rec.Code, rec.Header().Get("Location"))
	}
	e2 := newSettingsEnv(t)
	rec = e2.do("POST", "/welcome", url.Values{"path": {dir}, "name": {""}}, "HX-Request", "true")
	if got := rec.Header().Get("HX-Redirect"); got != "/welcome/embeddings" {
		t.Errorf("HX-Redirect = %q, want /welcome/embeddings", got)
	}
}

func TestStepTwoShowsTheCatalogWithAWayToSkip(t *testing.T) {
	e := newSettingsEnv(t, library.SourceConfig{Name: "docs", Path: docsDir(t, map[string]string{"a.md": "# A\n"})})
	rec := e.do("GET", "/welcome/embeddings", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; step 2 must not redirect even with Sources", rec.Code)
	}
	body := rec.Body.String()
	mustContain(t, body, "Paso 2 de 3 · Búsqueda por significado", `href="/welcome/librarian">Saltar por ahora`,
		`href="/welcome/embeddings/ollama"`, `href="/welcome/embeddings/openai"`, "Otras opciones")
	mustNotContain(t, body, `href="/settings/embeddings/`, "Volver a Ajustes")
}

func TestStepTwoDetailIsTheSettingsDetailAndUnknownIdsAre404(t *testing.T) {
	e := newSettingsEnv(t)
	rec := e.do("GET", "/welcome/embeddings/ollama", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	mustContain(t, body, "Prepáralo", "ollama pull nomic-embed-text", `href="/welcome/embeddings"`, `name="context" value="welcome"`)
	if rec := e.do("GET", "/welcome/embeddings/cohere", nil); rec.Code != http.StatusNotFound {
		t.Errorf("unknown id: status = %d, want 404", rec.Code)
	}
	if !strings.Contains(e.do("GET", "/settings/embeddings/ollama", nil).Body.String(), "Prepáralo") {
		t.Error("settings detail changed")
	}
}

func TestSavingFromStepTwoLeadsToStepThree(t *testing.T) {
	e := newSettingsEnv(t)
	rec := e.do("POST", "/settings/embeddings", url.Values{"provider": {"none"}, "context": {"welcome"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	mustContain(t, body, "Activado", `href="/welcome/librarian">Continuar`)
	mustNotContain(t, body, "Volver a Ajustes", "Ir a la biblioteca")
}

func TestSavingFromSettingsOrWithAnUnknownContextOffersSettings(t *testing.T) {
	for _, ctx := range []string{"", "settings", "bogus"} {
		e := newSettingsEnv(t)
		rec := e.do("POST", "/settings/embeddings", url.Values{"provider": {"none"}, "context": {ctx}})
		body := rec.Body.String()
		mustContain(t, body, "Activado", "Volver a Ajustes")
		mustNotContain(t, body, "Ir a la biblioteca", "/welcome/")
	}
}

func TestErrorsFromStepTwoStayInStepTwo(t *testing.T) {
	e := newSettingsEnv(t)
	rec := e.do("POST", "/settings/embeddings", url.Values{"provider": {"other"}, "endpoint": {""}, "model": {""}, "context": {"welcome"}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", rec.Code)
	}
	body := rec.Body.String()
	mustContain(t, body, `name="context" value="welcome"`, `href="/welcome/embeddings"`)
	mustNotContain(t, body, `href="/settings/embeddings"`)
}

func TestTheFirstWelcomeStepSaysItIsStepOneOfThree(t *testing.T) {
	mustContain(t, newSettingsEnv(t).do("GET", "/welcome", nil).Body.String(), "Paso 1 de 3 · Tu carpeta")
}

// The status indicator lives at the foot of the sidebar, on the left.
func TestSavedNoticesPointToTheStatusIndicatorOnTheLeft(t *testing.T) {
	e := newSettingsEnv(t)
	dir := docsDir(t, map[string]string{"a.md": "# A\n"})
	body := e.do("POST", "/settings", url.Values{"path": {dir}, "name": {"docs"}}).Body.String()
	mustContain(t, body, "abajo a la izquierda")
	mustNotContain(t, body, "abajo a la derecha")
}

// Boosted links swap only #page, so a welcome page without the tree would
// leave the sidebar empty on the way to the library.
func TestStepTwoPagesKeepTheDocumentTreeInTheSidebar(t *testing.T) {
	e := newSettingsEnv(t, library.SourceConfig{Name: "docs", Path: docsDir(t, map[string]string{"a.md": "# A\n"})})
	if _, err := e.lib.Index(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/welcome/embeddings", "/welcome/embeddings/ollama"} {
		mustContain(t, e.do("GET", path, nil).Body.String(), `<nav class="tree">`)
	}
	body := e.do("POST", "/settings/embeddings", url.Values{"provider": {"none"}, "context": {"welcome"}}).Body.String()
	mustContain(t, body, `<nav class="tree">`)
}
