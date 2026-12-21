package tests

import (
	"net/http/httptest"

	"github.com/dduyn/sparck/internal/library"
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

	mustContain(t, body, "fake-v1", "pendientes", "status-error", "con un error")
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

func TestStatusNeverShowsTheProviderResponseBody(t *testing.T) {
	const key = "secret-key-ECHOED-9999"
	echo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "bad request from "+r.Header.Get("Authorization"), http.StatusInternalServerError)
	}))
	t.Cleanup(echo.Close)
	t.Setenv("STATUS_TEST_KEY", key)
	lib, err := openProvider(t, library.EmbeddingsConfig{Provider: "openai", Endpoint: echo.URL, Model: "m", APIKeyEnv: "STATUS_TEST_KEY"})
	if err != nil {
		t.Fatal(err)
	}
	mustIndex(t, lib)
	_ = lib.WaitEmbeddings(t.Context()) // fails: the provider answers 500
	get := serve(t, lib)

	partial := get("GET", "/status").Body.String()
	mustContain(t, partial, "status-error")
	mustNotContain(t, partial, key)
	mustNotContain(t, partial, "bad request from")
	page := get("GET", "/").Body.String()
	mustNotContain(t, page, key)
	mustNotContain(t, page, "bad request from")
	if e := status(t, lib).Embeddings.Error; strings.Contains(e, key) || strings.Contains(e, "bad request") {
		t.Errorf("Status.Embeddings.Error leaks the body: %q", e)
	}
}

func TestStatusClassifiesRejectedKeyAndUnreachableProvider(t *testing.T) {
	cases := map[string]struct {
		status int // 0: the provider is down
		want   string
	}{
		"rejected key": {http.StatusUnauthorized, "rechaza la clave"},
		"unreachable":  {0, "sin conexión"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			api := newProviderAPI(t, func([]string) any { return nil })
			endpoint := api.URL
			if c.status == 0 {
				api.Close()
			} else {
				api.setStatus(c.status)
			}
			lib, err := openProvider(t, library.EmbeddingsConfig{Provider: "ollama", Endpoint: endpoint, Model: "m"})
			if err != nil {
				t.Fatal(err)
			}
			mustIndex(t, lib)
			_ = lib.WaitEmbeddings(t.Context())

			mustContain(t, serve(t, lib)("GET", "/status").Body.String(), c.want)
		})
	}
}
