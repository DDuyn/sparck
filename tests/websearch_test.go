package tests

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func kitServer(t *testing.T) func(method, path string, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	return serve(t, openSpeckit(t))
}

// countResults cuenta los resultados pintados en la página.
func countResults(body string) int { return strings.Count(body, `<article class="result"`) }

func TestSearchPageIsDeepLinkableAndShowsEveryMatchingDocument(t *testing.T) {
	get := kitServer(t)

	rec := get("GET", "/search?q=zafiro")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	mustContain(t, body,
		"<!doctype html>",
		`<aside id="tree"`,
		`value="zafiro"`, // la barra de búsqueda recuerda la consulta al recargar
		"<title>zafiro",  // la consulta está en el título de la pestaña
		"9 documentos",   // los 9 documentos del fixture contienen la palabra
	)
	if n := countResults(body); n != 9 {
		t.Errorf("resultados pintados = %d, want 9", n)
	}
}

func TestEachResultShowsTypeTitleBreadcrumbAndHighlightedSnippet(t *testing.T) {
	get := kitServer(t)

	body := get("GET", "/search?q=zafiro&type=plan").Body.String()

	mustContain(t, body,
		`<span class="badge badge-plan">plan</span>`,
		"Plan de login", // título
		"specs/001-login/plan.md",
		`<p class="breadcrumb">Plan de login</p>`,
		`<mark>zafiro</mark>`, // término resaltado en el snippet
		"001",                 // id de spec
	)
}

func TestResultLinksOpenTheDocumentAtTheMatchingSection(t *testing.T) {
	get := serve(t, openChunks(t))

	body := get("GET", "/search?q=topacio").Body.String()
	mustContain(t, body, `href="/doc/kit/constitution.md#i-biblioteca-primero"`)

	// Anclas con letras no ASCII: van escapadas en la URL.
	body = get("GET", "/search?q=turmalina").Body.String()
	mustContain(t, body, `href="/doc/kit/ranking.md#secci%C3%B3n-dedicada"`)

	// Texto antes del primer encabezado: no hay ancla a la que saltar.
	body = get("GET", "/search?q=cuarzo").Body.String()
	mustContain(t, body, `href="/doc/kit/constitution.md"`)
	mustNotContain(t, body, `constitution.md#"`)
}

func TestFiltersNarrowTheResults(t *testing.T) {
	get := kitServer(t)

	cases := []struct {
		query string
		want  int
	}{
		{"q=zafiro", 9},
		{"q=zafiro&type=plan", 1},
		{"q=zafiro&type=spec", 2},
		{"q=zafiro&spec=001", 4},
		{"q=zafiro&spec=002", 1},
		{"q=zafiro&source=kit&type=spec&spec=001", 1}, // los filtros se combinan
		{"q=zafiro&source=otra", 0},
		{"q=zafiro&type=no-existe", 0},
		{"q=zafiro&source=&type=&spec=", 9}, // filtros vacíos no filtran
	}
	for _, tc := range cases {
		body := get("GET", "/search?"+tc.query).Body.String()
		if n := countResults(body); n != tc.want {
			t.Errorf("%s: %d resultados, want %d", tc.query, n, tc.want)
		}
	}
}

func TestSearchBoxAndFiltersAreOnEveryFullPage(t *testing.T) {
	get := kitServer(t)

	// También en una página que no es de búsqueda: se puede empezar desde cualquier sitio.
	body := get("GET", "/doc/kit/constitution.md").Body.String()

	mustContain(t, body,
		`id="searchform"`,
		`hx-get="/search"`,
		`delay:250ms`, // debounce
		`id="q"`,
		`name="q"`,
		`<select name="source">`, `<option value="kit"`,
		`<select name="type">`, `<option value="plan"`, `<option value="constitution"`,
		`name="spec"`,
	)
}

func TestFilterControlsReflectTheActiveFilters(t *testing.T) {
	get := kitServer(t)

	body := get("GET", "/search?q=zafiro&type=plan&spec=001").Body.String()

	mustContain(t, body,
		`<option value="plan" selected>`,
		`name="spec" value="001"`,
		`<details class="filters" open>`, // con filtros activos el panel se muestra abierto
	)
	mustNotContain(t, body, `<option value="spec" selected>`)

	idle := get("GET", "/search?q=zafiro").Body.String()
	mustContain(t, idle, `<details class="filters">`)
}

func TestNoResultsExplainsItselfAndSuggestsDroppingFilters(t *testing.T) {
	get := kitServer(t)

	plain := get("GET", "/search?q=nadaquecoincida")
	if plain.Code != http.StatusOK {
		t.Fatalf("status = %d, una búsqueda sin resultados no es un error", plain.Code)
	}
	mustContain(t, plain.Body.String(), "No hay resultados", "nadaquecoincida")
	mustNotContain(t, plain.Body.String(), "quitar los filtros")

	filtered := get("GET", "/search?q=zafiro&source=otra").Body.String()
	mustContain(t, filtered, "No hay resultados", "quitar los filtros")
}

func TestAnEmptyQueryAsksForSomethingToSearch(t *testing.T) {
	get := kitServer(t)

	for _, url := range []string{"/search", "/search?q=", "/search?q=%20%20"} {
		rec := get("GET", url)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status = %d", url, rec.Code)
		}
		mustContain(t, rec.Body.String(), "Escribe")
		mustNotContain(t, rec.Body.String(), "No hay resultados")
	}
}

func TestHtmxSearchReturnsTheFragmentAndSetsTheURL(t *testing.T) {
	get := kitServer(t)

	// Desde un documento: la primera búsqueda añade una entrada al historial...
	rec := get("GET", "/search?q=zafiro&source=&type=plan&spec=",
		"HX-Request", "true", "HX-Current-URL", "http://localhost:7777/doc/kit/constitution.md")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	mustContain(t, body, `<div id="page"`, "<title>zafiro", `<article class="result"`)
	mustNotContain(t, body, "<html", "<!doctype", `<aside id="tree"`, `id="searchform"`)
	// ...con la URL canónica (sin parámetros vacíos).
	if got := rec.Header().Get("HX-Push-Url"); got != "/search?q=zafiro&type=plan" {
		t.Errorf("HX-Push-Url = %q", got)
	}
	if got := rec.Header().Get("HX-Replace-Url"); got != "" {
		t.Errorf("HX-Replace-Url = %q, no debería estar", got)
	}

	// Estando ya en la búsqueda: las siguientes la reemplazan (el botón atrás no recorre cada tecla).
	rec = get("GET", "/search?q=zafiro+login",
		"HX-Request", "true", "HX-Current-URL", "http://localhost:7777/search?q=zafiro")
	if got := rec.Header().Get("HX-Replace-Url"); got != "/search?q=zafiro+login" {
		t.Errorf("HX-Replace-Url = %q", got)
	}
	if got := rec.Header().Get("HX-Push-Url"); got != "" {
		t.Errorf("HX-Push-Url = %q, no debería estar", got)
	}
}

func TestHtmxHistoryRestoreOfASearchGetsTheFullPage(t *testing.T) {
	get := kitServer(t)

	rec := get("GET", "/search?q=zafiro", "HX-Request", "true", "HX-History-Restore-Request", "true")

	mustContain(t, rec.Body.String(), "<!doctype html>", `<aside id="tree"`)
}

func TestTheQueryIsEscapedEverywhere(t *testing.T) {
	get := kitServer(t)

	body := get("GET", "/search?q=%3Cscript%3Ealert(1)%3C%2Fscript%3E&spec=%22%3E%3Cb%3E").Body.String()

	mustNotContain(t, body, "<script>alert(1)", `"><b>`)
	mustContain(t, body, "&lt;script&gt;")
}

func TestVeryBroadSearchesShowTheFirstResultsAndSayHowManyThereAre(t *testing.T) {
	lib, dir := tempLibrary(t)
	for i := 0; i < 60; i++ {
		writeFile(t, dir, fmt.Sprintf("doc%02d.md", i), fmt.Sprintf("# Doc %d\n\ncobre\n", i))
	}
	mustIndex(t, lib)
	get := serve(t, lib)

	body := get("GET", "/search?q=cobre").Body.String()

	if n := countResults(body); n != 50 {
		t.Errorf("resultados pintados = %d, want 50", n)
	}
	mustContain(t, body, "60 documentos", "50 primeros")
}

func TestSearchFailuresAre500WithoutLeakingDetails(t *testing.T) {
	lib := openSpeckit(t)
	get := serve(t, lib)
	lib.Close()

	rec := get("GET", "/search?q=zafiro")

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	mustContain(t, rec.Body.String(), "error interno")
	mustNotContain(t, strings.ToLower(rec.Body.String()), "sql")
}

func TestSearchRouteOnlyAnswersGET(t *testing.T) {
	get := kitServer(t)

	if rec := get("POST", "/search?q=zafiro"); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST /search = %d, want 405", rec.Code)
	}
}
