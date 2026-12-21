package tests

import (
	"github.com/dduyn/sparck/internal/library"
	"net/http"
	"strings"
	"testing"
)

func TestEachResultCarriesItsTypeColorClassAndIcon(t *testing.T) {
	get := kitServer(t)

	body := get("GET", "/search?q=zafiro&type=plan").Body.String()

	mustContain(t, body, `<article class="result result-plan"`, icon("map"))
}

func TestResultOfAnUnknownTypeFallsBackToTheDocColor(t *testing.T) {
	get := serve(t, openSpeckit(t, withRules(library.ClassifyRule{Pattern: "**", Type: "runbook"})))

	body := get("GET", "/search?q=zafiro").Body.String()

	mustContain(t, body, `<article class="result result-doc"`)
}

func TestEmptySearchShowsTheSparkAndTheShortcuts(t *testing.T) {
	get := kitServer(t)

	body := get("GET", "/search").Body.String()

	mustContain(t, body,
		`class="empty-state"`,
		`<svg class="spark-large"`,
		"<kbd>/</kbd>",
		"<kbd>Ctrl</kbd>+<kbd>K</kbd>",
	)
}

func TestNoResultsKeepsItsMessageAndTheFilterHint(t *testing.T) {
	get := kitServer(t)

	body := get("GET", "/search?q=nadaquecoincida&type=plan").Body.String()

	mustContain(t, body, "No hay resultados", "quitar los filtros")
	mustNotContain(t, body, `class="empty-state"`)
}

func TestResultsExposeTheMainLinkForTheKeyboard(t *testing.T) {
	get := kitServer(t)

	body := get("GET", "/search?q=zafiro").Body.String()

	if n, want := strings.Count(body, `data-result-link`), countResults(body); n != want {
		t.Errorf("main links = %d, want one per result (%d)", n, want)
	}
	mustContain(t, body, `<ol class="result-list"`)
}

func TestResultsKeyboardScriptIsServedAndLoaded(t *testing.T) {
	get := kitServer(t)

	layout := get("GET", "/search?q=zafiro").Body.String()
	mustContain(t, layout, `<script src="/static/results.js" defer></script>`)

	rec := get("GET", "/static/results.js")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	mustContain(t, rec.Body.String(), "ArrowDown", "ArrowUp", "Enter", "htmx:afterSwap")
}
