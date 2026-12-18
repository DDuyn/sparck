package tests

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DDuyn-ENC/library"
	"github.com/DDuyn-ENC/library/internal/web"
)

// serve levanta el servidor web sobre lib y devuelve una función para hacerle
// peticiones. headers son pares clave, valor.
func serve(t *testing.T, lib *library.Library) func(method, path string, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	h, err := web.New(lib)
	if err != nil {
		t.Fatalf("web.New: %v", err)
	}
	return func(method, path string, headers ...string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		for i := 0; i+1 < len(headers); i += 2 {
			req.Header.Set(headers[i], headers[i+1])
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
}

func readerServer(t *testing.T) func(method, path string, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	return serve(t, openFixture(t, "reader"))
}

const specURL = "/doc/reader/specs/001-login/spec.md"

func mustContain(t *testing.T, body string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(body, w) {
			t.Errorf("la respuesta no contiene %q\n%s", w, body)
		}
	}
}

func mustNotContain(t *testing.T, body string, nots ...string) {
	t.Helper()
	for _, n := range nots {
		if strings.Contains(body, n) {
			t.Errorf("la respuesta no debería contener %q\n%s", n, body)
		}
	}
}

func TestDocumentPageIsAFullPageWithTreeContentAndTOC(t *testing.T) {
	get := readerServer(t)

	rec := get("GET", specURL)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type = %q", ct)
	}
	mustContain(t, rec.Body.String(),
		"<!doctype html>",
		"<title>Spec de login",
		`<aside id="tree"`,
		`href="`+specURL+`"`, // el documento aparece en el árbol
		`<nav id="toc"`,
		`href="#requisitos"`,   // el TOC enlaza a las secciones
		`<h2 id="requisitos">`, // el contenido está renderizado
		`<table>`,
	)
}

func TestTreeMarksTheCurrentDocumentAndOpensItsBranch(t *testing.T) {
	get := readerServer(t)

	body := get("GET", specURL).Body.String()

	mustContain(t, body,
		`aria-current="page"`,
		`<details class="node-folder" open>`, // la carpeta que contiene el documento está abierta
	)
	// Solo el documento actual está marcado.
	if n := strings.Count(body, `aria-current="page"`); n != 1 {
		t.Errorf("aria-current aparece %d veces, want 1", n)
	}
}

func TestHtmxRequestsGetOnlyThePageFragment(t *testing.T) {
	get := readerServer(t)

	rec := get("GET", specURL, "HX-Request", "true")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	mustContain(t, body,
		`<div id="page"`,
		"<title>Spec de login", // htmx actualiza el título con el <title> del fragmento
		`<nav id="toc"`,
		`<h2 id="requisitos">`,
	)
	mustNotContain(t, body, "<html", "<!doctype", `<aside id="tree"`)
	if v := rec.Header().Get("Vary"); !strings.Contains(v, "HX-Request") {
		t.Errorf("Vary = %q, debe incluir HX-Request (misma URL, dos respuestas)", v)
	}
}

func TestHtmxHistoryRestoreGetsTheFullPage(t *testing.T) {
	get := readerServer(t)

	// Al volver atrás sin caché, htmx pide la URL y espera la página completa.
	rec := get("GET", specURL, "HX-Request", "true", "HX-History-Restore-Request", "true")

	mustContain(t, rec.Body.String(), "<!doctype html>", `<aside id="tree"`)
}

func TestPercentEncodedDocumentPathsWork(t *testing.T) {
	get := readerServer(t)
	guide := "/doc/reader/docs/gu%C3%ADa%20de%20uso.md"

	page := get("GET", guide)
	if page.Code != http.StatusOK {
		t.Fatalf("status = %d", page.Code)
	}
	mustContain(t, page.Body.String(), "membrillo", `href="`+guide+`"`)
}

func TestMissingDocumentIsA404WithAClearMessage(t *testing.T) {
	get := readerServer(t)

	full := get("GET", "/doc/reader/nada/no-existe.md")
	if full.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", full.Code)
	}
	mustContain(t, full.Body.String(),
		"no existe",
		"nada/no-existe.md",
		`<aside id="tree"`, // se puede seguir navegando desde la página de error
	)

	partial := get("GET", "/doc/reader/nada/no-existe.md", "HX-Request", "true")
	if partial.Code != http.StatusNotFound {
		t.Fatalf("htmx: status = %d, want 404", partial.Code)
	}
	mustContain(t, partial.Body.String(), `<div id="page"`, "no existe")
	mustNotContain(t, partial.Body.String(), "<html")
}

func TestUnknownRoutesAre404AndOtherMethodsAre405(t *testing.T) {
	get := readerServer(t)

	if rec := get("GET", "/no-existe"); rec.Code != http.StatusNotFound {
		t.Errorf("GET /no-existe = %d, want 404", rec.Code)
	}
	if rec := get("GET", "/doc/reader/"); rec.Code != http.StatusNotFound {
		t.Errorf("GET /doc/reader/ (sin ruta de documento) = %d, want 404", rec.Code)
	}
	if rec := get("POST", specURL); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST = %d, want 405", rec.Code)
	}
}

func TestHomeShowsTheTreeAndAnEmptyLibraryExplainsItself(t *testing.T) {
	get := readerServer(t)
	home := get("GET", "/")
	if home.Code != http.StatusOK {
		t.Fatalf("status = %d", home.Code)
	}
	mustContain(t, home.Body.String(), "<!doctype html>", `<aside id="tree"`, `href="`+specURL+`"`)

	partial := get("GET", "/", "HX-Request", "true")
	mustContain(t, partial.Body.String(), `<div id="page"`)
	mustNotContain(t, partial.Body.String(), "<html")

	empty, _ := tempLibrary(t)
	rec := serve(t, empty)("GET", "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("biblioteca vacía: status = %d", rec.Code)
	}
	mustContain(t, rec.Body.String(), "No hay documentos")
}

func TestDocumentPageShowsItsMetadata(t *testing.T) {
	get := readerServer(t)

	body := get("GET", "/doc/reader/notes/with-frontmatter.md").Body.String()

	mustContain(t, body,
		"notes/with-frontmatter.md", // ruta
		"reader",                    // Fuente
		"draft",                     // valor del frontmatter
		"status",                    // clave del frontmatter
		"uno, dos",                  // listas legibles
	)
	mustNotContain(t, body, "[uno dos]")
}

func TestRawHTMLInDocumentsIsNotServed(t *testing.T) {
	get := readerServer(t)

	body := get("GET", "/doc/reader/unsafe.md").Body.String()

	mustNotContain(t, body, `<script>alert`, "javascript:")
}

func TestEmbeddedStaticAssetsAreServed(t *testing.T) {
	get := readerServer(t)

	cases := map[string]string{
		"/static/app.css":                 "text/css",
		"/static/app.js":                  "javascript",
		"/static/vendor/htmx.min.js":      "javascript",
		"/static/vendor/highlight.min.js": "javascript",
		"/static/vendor/highlight.css":    "text/css",
		"/static/vendor/mermaid.min.js":   "javascript",
	}
	for path, wantType := range cases {
		rec := get("GET", path)
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status = %d", path, rec.Code)
			continue
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, wantType) {
			t.Errorf("%s: Content-Type = %q, want %q", path, ct, wantType)
		}
	}
	if rec := get("GET", "/static/no-existe.css"); rec.Code != http.StatusNotFound {
		t.Errorf("asset inexistente: status = %d, want 404", rec.Code)
	}
}

func TestInternalErrorsAre500WithoutLeakingDetails(t *testing.T) {
	lib := openFixture(t, "reader")
	get := serve(t, lib)
	lib.Close() // el índice deja de estar disponible

	rec := get("GET", specURL)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	mustContain(t, rec.Body.String(), "error interno")
	mustNotContain(t, strings.ToLower(rec.Body.String()), "sql", "database")
}
