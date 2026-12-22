package tests

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestSecondaryPagesShareAPageHeadWithAnIconAndTheTitle(t *testing.T) {
	get := serve(t, openSpeckit(t))
	e := newSettingsEnv(t)

	cases := []struct {
		name, body, icon, title string
	}{
		{"specs", get("GET", "/specs").Body.String(), "layers", "Specs"},
		{"settings", e.do("GET", "/settings", nil).Body.String(), "gear", "Ajustes"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			mustContain(t, c.body, `<header class="page-head">`+icon(c.icon)+`<h1>`+c.title+`</h1>`)
		})
	}
}

func TestWelcomeShowsTheSparkAndAPrimaryStartButton(t *testing.T) {
	e := newSettingsEnv(t)

	body := e.do("GET", "/welcome", nil).Body.String()

	mustContain(t, body,
		`<header class="page-head page-head-hero">`,
		`class="spark-large"`,
		`<h1>Bienvenida a Sparck</h1>`,
		`<button type="submit" class="primary">Empezar</button>`,
	)
}

func TestSettingsGroupsSourcesAndEmbeddingsInPanelsWithTheirAnchors(t *testing.T) {
	e := newSettingsEnv(t)

	body := e.do("GET", "/settings", nil).Body.String()

	mustContain(t, body,
		`<details class="card" id="sources" open><summary class="card-head"><h2>Carpetas (Fuentes)</h2></summary>`,
		`<details class="card provider-summary" id="embeddings" open><summary class="card-head"><h2>Búsqueda por significado</h2></summary>`,
	)
}

func TestFieldErrorsAndNoticesKeepTheirMarkupInsideThePanel(t *testing.T) {
	e := newSettingsEnv(t)

	rec := e.do("POST", "/welcome", url.Values{"path": {"/no/such/folder"}, "name": {"x"}})

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", rec.Code)
	}
	body := rec.Body.String()
	mustContain(t, body, `<p class="field-error" role="alert">`, `<details class="card" open><summary class="card-head"><h2>Tu carpeta</h2></summary>`)
	if strings.Count(body, `<fieldset class="source-row">`) != 1 {
		t.Errorf("the source row should appear once")
	}
}

func TestNotFoundAndErrorPagesShowTheSparkAndAButtonHome(t *testing.T) {
	get := serve(t, openBasic(t))

	notFound := get("GET", "/no-such-page")
	if notFound.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", notFound.Code)
	}
	mustContain(t, notFound.Body.String(),
		`<main id="content" class="message">`,
		`class="spark-large"`,
		`<a class="button" href="/">Volver al inicio</a>`,
	)
}
