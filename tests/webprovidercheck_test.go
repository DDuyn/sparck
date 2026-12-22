package tests

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

const checkPath = "/settings/embeddings/check"

func ollamaWithModels(t *testing.T, names ...string) *providerAPI {
	api := ollamaAPI(t)
	ms := []map[string]any{}
	for _, n := range names {
		ms = append(ms, map[string]any{"name": n})
	}
	api.models = map[string]any{"models": ms}
	return api
}

func TestCheckSaysTheProviderRespondsAndListsEmbeddingModelsFirst(t *testing.T) {
	api := ollamaWithModels(t, "llama3", "mxbai-embed-large", "Nomic-EMBED-text", "gemma")
	e := newSettingsEnv(t)
	rec := e.do("POST", checkPath, url.Values{"provider": {"ollama"}, "endpoint": {api.URL}})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	mustContain(t, body, "responde", `type="radio" name="model" value="mxbai-embed-large"`, `value="Nomic-EMBED-text"`, "Otros modelos", `value="llama3"`, "Otro…")
	if strings.Index(body, `value="mxbai-embed-large"`) > strings.Index(body, "Otros modelos") ||
		strings.Index(body, `value="llama3"`) < strings.Index(body, "Otros modelos") {
		t.Error("embedding models go above «Otros modelos», the rest inside it")
	}
}

func TestCheckMarksTheCatalogDefaultAsRecommended(t *testing.T) {
	api := ollamaWithModels(t, "mxbai-embed-large", "nomic-embed-text")
	e := newSettingsEnv(t)
	body := e.do("POST", checkPath, url.Values{"provider": {"ollama"}, "endpoint": {api.URL}}).Body.String()
	mustContain(t, body, `value="nomic-embed-text" checked`, "recomendado")
	if strings.Count(body, "recomendado") != 1 {
		t.Errorf("only the default is recommended")
	}
}

func TestCheckKeepsTheModelAlreadyChosenAndTypedOnesUnderOther(t *testing.T) {
	api := ollamaWithModels(t, "mxbai-embed-large", "nomic-embed-text")
	e := newSettingsEnv(t)
	body := e.do("POST", checkPath, url.Values{"provider": {"ollama"}, "endpoint": {api.URL}, "model": {"mxbai-embed-large"}}).Body.String()
	mustContain(t, body, `value="mxbai-embed-large" checked`)
	body = e.do("POST", checkPath, url.Values{"provider": {"ollama"}, "endpoint": {api.URL}, "model": {"my-model"}}).Body.String()
	mustContain(t, body, `name="model_other" value="my-model"`)
}

func TestTheModelPickedInTheListIsTheOneSaved(t *testing.T) {
	api := ollamaWithModels(t, "mxbai-embed-large", "nomic-embed-text")
	e := newSettingsEnv(t)
	if rec := e.do("POST", "/settings/embeddings", url.Values{"provider": {"ollama"}, "endpoint": {api.URL}, "model": {"mxbai-embed-large"}}); rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := e.lib.Config().Embeddings.Model; got != "mxbai-embed-large" {
		t.Errorf("model = %q", got)
	}
	if rec := e.do("POST", "/settings/embeddings", url.Values{"provider": {"ollama"}, "endpoint": {api.URL}, "model": {"__other"}, "model_other": {"custom-embed"}}); rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := e.lib.Config().Embeddings.Model; got != "custom-embed" {
		t.Errorf("model = %q, want the typed one", got)
	}
}

func TestCheckExplainsHowToGetAnEmbeddingModelWhenThereIsNone(t *testing.T) {
	api := ollamaWithModels(t, "llama3")
	e := newSettingsEnv(t)
	body := e.do("POST", checkPath, url.Values{"provider": {"ollama"}, "endpoint": {api.URL}}).Body.String()
	mustContain(t, body, "ningún modelo de embeddings", `<code class="cmd"`, "ollama pull nomic-embed-text", `data-copy="ollama pull nomic-embed-text"`, "Otro…")

	// A Provider without a command points to its models link.
	oa := openaiAPI(t)
	oa.models = map[string]any{"data": []map[string]any{{"id": "gpt-4o"}}}
	body = e.do("POST", checkPath, url.Values{"provider": {"other"}, "endpoint": {oa.URL}}).Body.String()
	if strings.Contains(body, "data-copy") {
		t.Error("no command expected")
	}
}

func TestCheckExplainsAFailureWithTheCatalogHelpAndNeverTheErrorText(t *testing.T) {
	api := ollamaAPI(t)
	closed := api.URL
	api.Close()
	e := newSettingsEnv(t)
	body := e.do("POST", checkPath, url.Values{"provider": {"ollama"}, "endpoint": {closed}}).Body.String()
	mustContain(t, body, "Sin conexión con el Proveedor.", "ollama.com", "nomic-embed-text")
	mustNotContain(t, body, "connection refused", "dial")
}

func TestCheckFailureLeavesTheCatalogSuggestionsInTheModelStep(t *testing.T) {
	api := ollamaAPI(t)
	closed := api.URL
	api.Close()
	e := newSettingsEnv(t)
	body := e.do("POST", checkPath, url.Values{"provider": {"ollama"}, "endpoint": {closed}}).Body.String()
	mustContain(t, body, `name="model" value="nomic-embed-text"`)
	mustNotContain(t, body, `type="radio"`)
}

func TestCheckNeverEchoesTheKey(t *testing.T) {
	const key = "sk-secret-ECHOED-9999"
	oa := openaiAPI(t)
	e := newSettingsEnv(t)
	body := e.do("POST", checkPath, url.Values{"provider": {"openai"}, "endpoint": {oa.URL}, "api_key": {key}}).Body.String()
	mustNotContain(t, body, key)
	body = e.do("POST", checkPath, url.Values{"provider": {"other"}, "endpoint": {oa.URL}, "api_key": {key}}).Body.String()
	mustNotContain(t, body, key)
}

func TestCheckIsProtectedAgainstForeignOrigins(t *testing.T) {
	e := newSettingsEnv(t)
	if rec := e.do("POST", checkPath, url.Values{"provider": {"ollama"}}, "Origin", "http://evil.example"); rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", rec.Code)
	}
}

func TestTheDetailAsksForTheCheckByItselfOnlyWhenItHasWhatItNeeds(t *testing.T) {
	e := newSettingsEnv(t)
	auto := `hx-include="closest form" hx-trigger="load"`
	mustContain(t, detail(e, "ollama"), `hx-post="/settings/embeddings/check"`, auto) // default address, no key
	mustNotContain(t, detail(e, "other"), auto)                                       // no address
	mustNotContain(t, detail(e, "openai"), auto)                                      // asks for a key, has none
	mustContain(t, detail(e, "openai"), `hx-post="/settings/embeddings/check"`, "Comprobar")
	mustNotContain(t, detail(e, "none"), "/settings/embeddings/check")

	e.do("POST", "/settings/embeddings", url.Values{"provider": {"openai"}, "model": {"text-embedding-3-small"}, "api_key": {"sk-saved-key-1234"}})
	mustContain(t, detail(e, "openai"), auto) // saved key
}

func TestAnEnvironmentVariableWithValueCountsAsAKeyForTheAutomaticCheck(t *testing.T) {
	e := newSettingsEnv(t)
	t.Setenv("SPARCK_TEST_KEY", "value")
	e.do("POST", "/settings/embeddings", url.Values{"provider": {"openai"}, "model": {"m"}, "api_key_env": {"SPARCK_TEST_KEY"}})
	mustContain(t, detail(e, "openai"), `hx-include="closest form" hx-trigger="load"`)
	t.Setenv("SPARCK_TEST_KEY", "")
	mustNotContain(t, detail(e, "openai"), `hx-include="closest form" hx-trigger="load"`)
}

func TestTheOldModelListingIsGone(t *testing.T) {
	e := newSettingsEnv(t)
	for _, id := range []string{"ollama", "openai", "other"} {
		mustNotContain(t, detail(e, id), "Listar modelos", "<datalist", "/settings/embeddings/models")
	}
	if rec := e.do("POST", "/settings/embeddings/models", url.Values{"provider": {"ollama"}}); rec.Code == http.StatusOK {
		t.Error("the old route must be gone")
	}
}

func TestProvidersThatCannotListOfferTheCatalogSuggestionsInTheModelStep(t *testing.T) {
	e := newSettingsEnv(t)
	mustContain(t, detail(e, "ollama"), "Recomendado: <strong>nomic-embed-text</strong>")
	mustNotContain(t, detail(e, "ollama"), `type="radio"`)
}

// The page's <body> targets #page for boosted navigation; the automatic check
// must name its own target or its answer replaces the whole page.
func TestTheAutomaticCheckSwapsOnlyItsResultNotThePage(t *testing.T) {
	e := newSettingsEnv(t)
	for _, path := range []string{"/settings/embeddings/ollama", "/welcome/embeddings/ollama"} {
		body := e.do("GET", path, nil).Body.String()
		mustContain(t, body, `<span id="check-result" aria-live="polite" hx-target="this" hx-post="/settings/embeddings/check" hx-include="closest form" hx-trigger="load"`)
	}
}

// Ollama lists its models with their tag («nomic-embed-text:latest»), and a
// name without a tag means the same model.
func TestCheckRecognizesOllamaModelsListedWithTheLatestTag(t *testing.T) {
	api := ollamaWithModels(t, "mxbai-embed-large:latest", "nomic-embed-text:latest")
	cases := map[string]struct{ model, checked string }{
		"nothing chosen yet":        {"", "nomic-embed-text"},
		"chosen without the tag":    {"nomic-embed-text", "nomic-embed-text"},
		"chosen with the tag":       {"nomic-embed-text:latest", "nomic-embed-text:latest"},
		"another one, without tag":  {"mxbai-embed-large", "mxbai-embed-large"},
		"another one, with its tag": {"mxbai-embed-large:latest", "mxbai-embed-large:latest"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			e := newSettingsEnv(t)
			body := e.do("POST", checkPath, url.Values{"provider": {"ollama"}, "endpoint": {api.URL}, "model": {c.model}}).Body.String()
			// The chosen model keeps its spelling: saving another one would recalculate every vector.
			mustContain(t, body, `value="`+c.checked+`" checked`)
			if n := strings.Count(body, "recomendado"); n != 1 {
				t.Errorf("recommended marks = %d, want 1", n)
			}
			if n := strings.Count(body, `type="radio"`); n != 3 {
				t.Errorf("choices = %d, want the two models and «Otro…»", n)
			}
		})
	}
}

func TestCheckDoesNotConfuseOtherTagsOrProvidersWithTheLatestTag(t *testing.T) {
	e := newSettingsEnv(t)
	api := ollamaWithModels(t, "nomic-embed-text:v1.5")
	body := e.do("POST", checkPath, url.Values{"provider": {"ollama"}, "endpoint": {api.URL}}).Body.String()
	mustNotContain(t, body, "recomendado")

	oa := openaiAPI(t)
	oa.models = map[string]any{"data": []map[string]any{{"id": "my-embed:latest"}}}
	body = e.do("POST", checkPath, url.Values{"provider": {"other"}, "endpoint": {oa.URL}, "model": {"my-embed"}}).Body.String()
	mustContain(t, body, `value="my-embed:latest"`, `name="model_other" value="my-embed"`)
}

// After a 422 the detail checks the Provider by itself, and the answer replaces
// #model-choices: the error of the field must live outside it to survive.
func TestTheModelErrorSurvivesTheAutomaticCheck(t *testing.T) {
	api := ollamaWithModels(t, "nomic-embed-text:latest")
	e := newSettingsEnv(t)
	rec := e.do("POST", "/settings/embeddings", url.Values{"provider": {"ollama"}, "endpoint": {api.URL}, "model": {"__other"}, "model_other": {""}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", rec.Code)
	}
	body := rec.Body.String()
	mustContain(t, body, `hx-trigger="load"`, "Indica el modelo.")
	_, rest, ok := strings.Cut(body, `<div id="model-choices">`)
	if !ok {
		t.Fatal("no #model-choices")
	}
	replaced, kept, _ := strings.Cut(rest, "</div>")
	mustNotContain(t, replaced, "Indica el modelo.")
	mustContain(t, kept, `data-field="model"`)
}
