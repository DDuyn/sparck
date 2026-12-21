package tests

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDocumentPageListsItsBacklinks(t *testing.T) {
	get := serve(t, openFixture(t, "links"))

	body := get("GET", "/doc/links/b.md").Body.String()

	mustContain(t, body,
		`id="backlinks"`,
		"Enlazado desde",
		`href="/doc/links/a.md"`,
		`href="/doc/links/sub/c.md"`,
	)
	// Cada backlink se identifica por el título del Documento que enlaza.
	mustContain(t, body, ">A</a>", ">C</a>")
}

func TestDocumentsNobodyLinksToHaveNoBacklinksPanel(t *testing.T) {
	get := serve(t, openFixture(t, "links"))

	body := get("GET", "/doc/links/d.md").Body.String()

	mustNotContain(t, body, `id="backlinks"`, "Enlazado desde")
}

func TestSpecsPageListsEverySpecWithLinksToItsArtifacts(t *testing.T) {
	get := serve(t, openSpeckit(t))

	rec := get("GET", "/specs")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	mustContain(t, body,
		"<!doctype html>",
		`<aside id="sidebar"`,
		"<title>Specs",
		"001", "login", "Spec de login",
		"002", "facturacion-mensual", "Facturación mensual",
		`href="/doc/kit/specs/001-login/spec.md"`,
		`href="/doc/kit/specs/001-login/plan.md"`,
		`href="/doc/kit/specs/001-login/tasks.md"`,
		`href="/doc/kit/specs/001-login/research.md"`,
		`<span class="badge badge-plan">`+icon("map")+`plan</span>`,
		`href="/doc/kit/specs/002-facturacion-mensual/spec.md"`,
	)
	// Dentro de una spec, los artefactos van en orden: spec, plan, tasks.
	i, j, k := strings.Index(body, "001-login/spec.md"), strings.Index(body, "001-login/plan.md"), strings.Index(body, "001-login/tasks.md")
	if !(i < j && j < k) {
		t.Errorf("artifact order: spec=%d plan=%d tasks=%d", i, j, k)
	}
	// Las specs en orden de id.
	if strings.Index(body, `class="spec-id">001`) > strings.Index(body, `class="spec-id">002`) {
		t.Error("specs should be sorted by id")
	}
}

func TestSpecsPageFragmentAndEmptyLibrary(t *testing.T) {
	get := serve(t, openSpeckit(t))
	partial := get("GET", "/specs", "HX-Request", "true")
	mustContain(t, partial.Body.String(), `<div id="page"`, "<title>Specs", "001")
	mustNotContain(t, partial.Body.String(), "<html", `<aside id="sidebar"`)

	empty, _ := tempLibrary(t)
	rec := serve(t, empty)("GET", "/specs")
	if rec.Code != http.StatusOK {
		t.Fatalf("empty library: status = %d", rec.Code)
	}
	mustContain(t, rec.Body.String(), "No hay specs")
}

func TestEveryFullPageLinksToTheSpecsPage(t *testing.T) {
	get := serve(t, openSpeckit(t))

	for _, url := range []string{"/", "/specs", "/search?q=zafiro", "/doc/kit/constitution.md"} {
		mustContain(t, get("GET", url).Body.String(), `href="/specs"`)
	}
}

func TestHomeShowsSourcesWithCountersByType(t *testing.T) {
	get := serve(t, openSpeckit(t))

	rec := get("GET", "/")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	mustContain(t, body,
		"<!doctype html>",
		`<aside id="sidebar"`,
		`<h2>`+icon("source")+`kit</h2>`,
		"9 documentos",
		`<span class="badge badge-spec">`+icon("layers")+`spec</span> <span class="n">2</span>`,
		`<span class="badge badge-skill">`+icon("zap")+`skill</span> <span class="n">2</span>`,
		`<span class="badge badge-constitution">`+icon("scroll")+`constitution</span> <span class="n">1</span>`,
	)
	partial := get("GET", "/", "HX-Request", "true")
	mustContain(t, partial.Body.String(), `<div id="page"`, "9 documentos")
	mustNotContain(t, partial.Body.String(), "<html")
}

func TestHomeListsRecentlyModifiedDocumentsNewestFirst(t *testing.T) {
	lib, dir := tempLibrary(t)
	for i, name := range []string{"viejo.md", "nuevo.md", "medio.md"} {
		writeFile(t, dir, name, "# "+strings.ToUpper(name[:1])+name[1:]+"\n\ntexto")
		mt := time.Date(2024, time.Month(1+[]int{0, 2, 1}[i]), 1, 10, 30, 0, 0, time.UTC) // ene, mar, feb
		if err := os.Chtimes(filepath.Join(dir, name), mt, mt); err != nil {
			t.Fatal(err)
		}
	}
	mustIndex(t, lib)

	body := serve(t, lib)("GET", "/").Body.String()
	// El árbol lateral también enlaza a estos documentos (por orden alfabético):
	// el orden que importa es el de la sección de recientes.
	i := strings.Index(body, `class="recent-docs"`)
	if i < 0 {
		t.Fatal("no recent documents section")
	}
	body = body[i:]

	n, m, v := strings.Index(body, `href="/doc/s/nuevo.md"`), strings.Index(body, `href="/doc/s/medio.md"`), strings.Index(body, `href="/doc/s/viejo.md"`)
	if n < 0 || !(n < m && m < v) {
		t.Errorf("recent order: new=%d middle=%d old=%d", n, m, v)
	}
	mustContain(t, body, `datetime="2024-03-01`) // la fecha va en un <time> legible por máquina
}

func TestHomeOfAnEmptyLibraryExplainsWhatToDo(t *testing.T) {
	empty, _ := tempLibrary(t)

	rec := serve(t, empty)("GET", "/")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	mustContain(t, rec.Body.String(), "No hay documentos", "sparck index")
}

func TestHomeAndSpecsFailuresAre500(t *testing.T) {
	lib := openSpeckit(t)
	get := serve(t, lib)
	lib.Close()

	for _, url := range []string{"/", "/specs"} {
		rec := get("GET", url)
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("%s: status = %d, want 500", url, rec.Code)
		}
		mustContain(t, rec.Body.String(), "error interno")
	}
}
