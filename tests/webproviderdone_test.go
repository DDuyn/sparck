package tests

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/dduyn/sparck/internal/library"
)

const embeddingsForm = `<form method="post" action="/settings/embeddings"`

func TestSavingReplacesTheFormWithADoneCardAndOneWayOut(t *testing.T) {
	e := newSettingsEnv(t)
	body := e.do("POST", "/settings/embeddings", url.Values{"provider": {"none"}}).Body.String()
	mustContain(t, body, "Activado", `<a class="button primary" href="/settings">Volver a Ajustes</a>`)
	mustNotContain(t, body, embeddingsForm, "Guardar y activar")

	body = e.do("POST", "/settings/embeddings", url.Values{"provider": {"none"}, "context": {"welcome"}}).Body.String()
	mustContain(t, body, `<a class="button primary" href="/welcome/librarian">Continuar</a>`)
	mustNotContain(t, body, embeddingsForm, "Volver a Ajustes")
}

func TestTextOnlyDoneCardSaysSearchIsByWordsAndShowsNoProgress(t *testing.T) {
	body := newSettingsEnv(t).do("POST", "/settings/embeddings", url.Values{"provider": {"none"}}).Body.String()
	mustContain(t, body, "por palabras")
	mustNotContain(t, body, `id="embedding-progress"`)
}

func TestTheDoneCardFollowsTheCalculationUntilItIsReady(t *testing.T) {
	api := ollamaAPI(t)
	api.gate = make(chan struct{})
	dir := docsDir(t, map[string]string{"a.md": "# A\n\nzafiro\n", "b.md": "# B\n\nrubí\n"})
	e := newSettingsEnv(t, library.SourceConfig{Name: "docs", Path: dir})

	rec := e.do("POST", "/settings/embeddings", url.Values{"provider": {"ollama"}, "endpoint": {api.URL}, "model": {"m"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	mustContain(t, rec.Body.String(), `id="embedding-progress"`, "Calculando", `hx-get="/settings/embeddings/progress"`, `hx-trigger="every 2s"`)

	part := e.do("GET", "/settings/embeddings/progress", nil, "HX-Request", "true").Body.String()
	mustContain(t, part, "Calculando", "de 2 fragmentos", `hx-trigger="every 2s"`)

	close(api.gate)
	waitEmbeddings(t, e.lib)
	part = e.do("GET", "/settings/embeddings/progress", nil, "HX-Request", "true").Body.String()
	mustContain(t, part, "Listo", "2 fragmentos")
	mustNotContain(t, part, "hx-trigger", "Calculando")
}

func TestTheProgressShowsAProviderFailure(t *testing.T) {
	api := ollamaAPI(t)
	dir := docsDir(t, map[string]string{"a.md": "# A\n\nzafiro\n"})
	e := newSettingsEnv(t, library.SourceConfig{Name: "docs", Path: dir})
	e.do("POST", "/settings/embeddings", url.Values{"provider": {"ollama"}, "endpoint": {api.URL}, "model": {"m"}})
	waitEmbeddings(t, e.lib)
	api.setStatus(http.StatusNotFound)
	e.do("POST", "/settings/embeddings", url.Values{"provider": {"ollama"}, "endpoint": {api.URL}, "model": {"other-model"}})
	_ = e.lib.WaitEmbeddings(t.Context())
	part := e.do("GET", "/settings/embeddings/progress", nil, "HX-Request", "true").Body.String()
	mustContain(t, part, "Con problemas", "other-model")
}
