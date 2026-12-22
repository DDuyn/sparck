package tests

import (
	"net/http"
	"net/url"
	"os"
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

func welcomeLibrarianForm(provider, endpoint, model string) url.Values {
	form := librarianForm(provider, endpoint, model)
	form.Set("context", "welcome")
	return form
}

func TestSavingFromStepThreeOffersTheLibraryAndAsking(t *testing.T) {
	api := newChatAPI(t, "unused")
	e := newSettingsEnv(t)
	rec := e.do("POST", "/settings/librarian", welcomeLibrarianForm("ollama", api.URL, "granite-test"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	body := rec.Body.String()
	mustContain(t, body, "Activado", `href="/">Ir a la biblioteca`, `href="/ask">Preguntar`, `href="/welcome/librarian"`)
	mustNotContain(t, body, "Volver a Ajustes", `href="/settings/librarian"`)
}

func TestDisablingTheLibrarianFromStepThreeDoesNotOfferAsking(t *testing.T) {
	body := newSettingsEnv(t).do("POST", "/settings/librarian", welcomeLibrarianForm("none", "", "")).Body.String()
	mustContain(t, body, "Activado", `href="/">Ir a la biblioteca`)
	mustNotContain(t, body, `href="/ask">Preguntar`, "Volver a Ajustes")
}

func TestFieldErrorsFromStepThreeStayInTheWelcome(t *testing.T) {
	rec := newSettingsEnv(t).do("POST", "/settings/librarian", welcomeLibrarianForm("other", "", ""))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", rec.Code)
	}
	body := rec.Body.String()
	mustContain(t, body, `data-field="endpoint"`, `data-field="model"`, `name="context" value="welcome"`, `href="/welcome/librarian"`)
	mustNotContain(t, body, `href="/settings/librarian"`)
}

func TestAnUnknownProviderFromStepThreeShowsTheWelcomeCatalog(t *testing.T) {
	rec := newSettingsEnv(t).do("POST", "/settings/librarian", welcomeLibrarianForm("cohere", "", ""))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", rec.Code)
	}
	body := rec.Body.String()
	mustContain(t, body, "Paso 3 de 3", `data-field="provider"`, `href="/welcome/librarian/ollama"`)
	mustNotContain(t, body, `href="/settings/librarian`)
}

func TestAFailedWriteFromStepThreeStaysInTheWelcome(t *testing.T) {
	api := newChatAPI(t, "unused")
	e := newSettingsEnv(t)
	// A directory where the YAML goes makes the write fail.
	if err := os.MkdirAll(e.cfgPath+"/blocked", 0o755); err != nil {
		t.Fatal(err)
	}
	rec := e.do("POST", "/settings/librarian", welcomeLibrarianForm("ollama", api.URL, "granite-test"))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422: %s", rec.Code, rec.Body)
	}
	body := rec.Body.String()
	mustContain(t, body, `data-field="provider"`, `name="context" value="welcome"`, `href="/welcome/librarian"`)
	mustNotContain(t, body, `href="/settings/librarian"`)
}
