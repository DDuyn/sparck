package tests

import (
	"net/http"
	"strings"
	"testing"
)

func TestStatusPartialShowsDocumentsAndChunksWithoutTheLayout(t *testing.T) {
	get := readerServer(t)

	rec := get("GET", "/status")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "<html") {
		t.Errorf("the status must be a partial, not a full page:\n%s", body)
	}
	mustContain(t, body, `id="status"`, "documentos", "fragmentos")
	mustNotContain(t, body, "embeddings")
}

func TestStatusPartialPollsItselfWithHtmx(t *testing.T) {
	body := readerServer(t)("GET", "/status").Body.String()

	mustContain(t, body, `hx-get="/status"`, `hx-trigger="every`, `hx-swap="outerHTML"`, `hx-target="this"`)
}

func TestEveryPageLoadsTheStatusIndicator(t *testing.T) {
	body := readerServer(t)("GET", "/").Body.String()

	mustContain(t, body, `hx-get="/status"`, `hx-trigger="load`)
}

func TestStatusPartialReportsPendingEmbeddingsAndProviderErrors(t *testing.T) {
	fake := newFake("fake-v1")
	fake.fail.Store(true)
	lib := openSemantic(t, "speckit", fake)
	_ = lib.WaitEmbeddings(t.Context()) // fails: the provider is down
	body := serve(t, lib)("GET", "/status").Body.String()

	mustContain(t, body, "fake-v1", "pendientes", "the provider is not responding")
}

func TestStatusPartialShowsEmbeddedCountWhenComplete(t *testing.T) {
	lib := openSemantic(t, "speckit", newFake("fake-v1"))
	waitEmbeddings(t, lib)
	body := serve(t, lib)("GET", "/status").Body.String()

	mustContain(t, body, "embeddings", "fake-v1")
	mustNotContain(t, body, "pendientes")
}

func TestPagesOfferAThemeToggleAndApplyTheSavedThemeBeforePainting(t *testing.T) {
	body := readerServer(t)("GET", "/").Body.String()

	mustContain(t, body, `id="theme-toggle"`, "localStorage")
}

func TestStylesheetDefinesALightAndADarkPalette(t *testing.T) {
	css := readerServer(t)("GET", "/static/app.css").Body.String()

	mustContain(t, css, `[data-theme="dark"]`, "prefers-color-scheme")
}
