package tests

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/dduyn/sparck/internal/library"
)

const githubModelsEndpoint = "https://models.github.ai/inference"

func TestSettingsOffersThePreparedProviders(t *testing.T) {
	body := newSettingsEnv(t).do("GET", "/settings", nil).Body.String()
	mustContain(t, body, `name="provider"`, "Ninguno", "OpenAI", "Ollama", "Otro compatible con OpenAI")
	mustNotContain(t, body, "GitHub Models", `value="github"`, "models:read")
}

func TestGitHubModelsIsNoLongerAProvider(t *testing.T) {
	e := newSettingsEnv(t)
	rec := e.do("POST", "/settings/embeddings", url.Values{"provider": {"github"}, "model": {"m"}, "api_key": {"k"}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", rec.Code)
	}
	mustContain(t, rec.Body.String(), "no es válida")
}

func TestAGitHubModelsEndpointIsTreatedAsAnyOtherCompatibleProvider(t *testing.T) {
	cfg := library.EmbeddingsConfig{Provider: "openai", Endpoint: githubModelsEndpoint, Model: "m"}
	if got := library.ProviderOf(cfg).ID; got != "other" {
		t.Errorf("flavor = %q, want other", got)
	}
	if !library.CanListModels(cfg) {
		t.Error("the model listing should be offered as for any other compatible provider")
	}
	e := newSettingsEnv(t)
	base := e.lib.Config()
	base.Embeddings = cfg
	if _, err := e.lib.Reconfigure(t.Context(), base); err != nil {
		t.Fatalf("a keyless config must validate like any other compatible one: %v", err)
	}
	mustContain(t, e.do("GET", "/settings", nil).Body.String(), `value="other" selected`)
}

func TestEachOptionAsksOnlyForWhatItNeeds(t *testing.T) {
	e := newSettingsEnv(t)
	fields := func(provider string) string {
		return e.do("GET", "/settings/embeddings/fields?provider="+provider, nil).Body.String()
	}
	mustNotContain(t, fields("none"), `name="model"`, `name="api_key"`)
	mustContain(t, fields("openai"), `name="model"`, `name="api_key"`)
	mustNotContain(t, fields("openai"), `name="endpoint"`)
	mustContain(t, fields("ollama"), `name="model"`, `name="endpoint"`, "http://localhost:11434")
	mustNotContain(t, fields("ollama"), `name="api_key"`)
	mustContain(t, fields("other"), `name="endpoint"`, `name="model"`, `name="api_key"`)
}

func TestListingModelsIsOfferedOnlyWhereTheProviderCanDoIt(t *testing.T) {
	e := newSettingsEnv(t)
	for provider, want := range map[string]bool{"none": false, "openai": true, "ollama": true, "other": true} {
		body := e.do("GET", "/settings/embeddings/fields?provider="+provider, nil).Body.String()
		if got := strings.Contains(body, "/settings/embeddings/models"); got != want {
			t.Errorf("%s: model listing control = %v, want %v", provider, got, want)
		}
		if provider != "none" && !strings.Contains(body, "/settings/embeddings/test") {
			t.Errorf("%s: missing the connection test", provider)
		}
	}
}

func TestSavingEachOptionWritesItsConfiguration(t *testing.T) {
	api := ollamaAPI(t)
	oa := openaiAPI(t)
	cases := []struct {
		name string
		form url.Values
		want library.EmbeddingsConfig
	}{
		{"ollama", url.Values{"provider": {"ollama"}, "endpoint": {api.URL}, "model": {"nomic-embed-text"}},
			library.EmbeddingsConfig{Provider: "ollama", Endpoint: api.URL, Model: "nomic-embed-text", BatchSize: 32}},
		{"openai with an environment variable", url.Values{"provider": {"openai"}, "model": {"text-embedding-3-small"}, "api_key_env": {"MY_OPENAI_KEY"}},
			library.EmbeddingsConfig{Provider: "openai", Model: "text-embedding-3-small", APIKeyEnv: "MY_OPENAI_KEY", BatchSize: 32}},
		{"other compatible server without key", url.Values{"provider": {"other"}, "endpoint": {oa.URL}, "model": {"local"}},
			library.EmbeddingsConfig{Provider: "openai", Endpoint: oa.URL, Model: "local", BatchSize: 32}},
		{"none", url.Values{"provider": {"none"}, "model": {"ignored"}},
			library.EmbeddingsConfig{Provider: "none", BatchSize: 32}},
	}
	t.Setenv("MY_OPENAI_KEY", "env-key")
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newSettingsEnv(t)
			rec := e.do("POST", "/settings/embeddings", c.form)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
			}
			cfg, err := library.LoadConfig(e.cfgPath)
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Embeddings != c.want {
				t.Errorf("saved = %+v, want %+v", cfg.Embeddings, c.want)
			}
			if got := e.lib.Config().Embeddings; got != c.want {
				t.Errorf("applied = %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestSavingAProviderAppliesItAndRecalculatesVectors(t *testing.T) {
	api := ollamaAPI(t)
	dir := docsDir(t, map[string]string{"a.md": "# Facturas\n\ncobros y dinero\n"})
	e := newSettingsEnv(t, library.SourceConfig{Name: "p", Path: dir})
	if _, err := e.lib.Index(t.Context()); err != nil {
		t.Fatal(err)
	}
	rec := e.do("POST", "/settings/embeddings", url.Values{"provider": {"ollama"}, "endpoint": {api.URL}, "model": {"nomic"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	waitEmbeddings(t, e.lib)
	if st := status(t, e.lib); !st.Embeddings.Enabled || st.Embeddings.Model != "nomic" || st.Embeddings.Embedded == 0 {
		t.Errorf("status = %+v, want the new provider embedding the chunks", st.Embeddings)
	}
}

func TestSavingAProviderValidatesBeforeWritingAnything(t *testing.T) {
	e := newSettingsEnv(t)
	cases := []struct {
		name string
		form url.Values
		want string
	}{
		{"model is required", url.Values{"provider": {"ollama"}}, "Indica el modelo"},
		{"other needs an endpoint", url.Values{"provider": {"other"}, "model": {"m"}}, "Indica la dirección"},
		{"OpenAI needs a key or a variable", url.Values{"provider": {"openai"}, "model": {"m"}}, "Pega una clave"},
		{"unknown option", url.Values{"provider": {"cohere"}}, "no es válida"},
	}
	for _, c := range cases {
		rec := e.do("POST", "/settings/embeddings", c.form)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: status = %d, want 422", c.name, rec.Code)
		}
		mustContain(t, rec.Body.String(), c.want, `class="field-error"`)
	}
	if _, err := os.Stat(e.cfgPath); err == nil {
		t.Error("an invalid submission must not write the YAML")
	}
	if _, err := os.Stat(e.creds); err == nil {
		t.Error("an invalid submission must not write credentials")
	}
}

func TestConnectionTestReportsSuccessInSpanish(t *testing.T) {
	api := openaiAPI(t)
	e := newSettingsEnv(t)
	rec := e.do("POST", "/settings/embeddings/test", url.Values{"provider": {"other"}, "endpoint": {api.URL}, "model": {"m"}, "api_key": {"typed-key-9999"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	mustContain(t, rec.Body.String(), "Funciona")
	if _, auths, _ := api.requests(); auths[0] != "Bearer typed-key-9999" {
		t.Errorf("the typed key should be used: %q", auths[0])
	}
	if _, err := os.Stat(e.cfgPath); err == nil {
		t.Error("testing must not save anything")
	}
	if _, err := os.Stat(e.creds); err == nil {
		t.Error("testing must not save the key")
	}
}

func TestConnectionTestSaysWhyItFailsWithoutLeakingTheKey(t *testing.T) {
	const key = "typed-key-LEAK-9999"
	cases := []struct {
		name   string
		status int
		want   string
	}{
		{"invalid key", http.StatusUnauthorized, "rechaza la clave"},
		{"unknown model", http.StatusNotFound, "no conoce el modelo"},
		{"server error", http.StatusInternalServerError, "ha respondido con un error"},
	}
	e := newSettingsEnv(t)
	for _, c := range cases {
		api := openaiAPI(t)
		api.setStatus(c.status)
		rec := e.do("POST", "/settings/embeddings/test", url.Values{"provider": {"other"}, "endpoint": {api.URL}, "model": {"m"}, "api_key": {key}})
		mustContain(t, rec.Body.String(), c.want)
		mustNotContain(t, rec.Body.String(), key)
	}
	api := openaiAPI(t)
	closed := api.URL
	api.Close()
	rec := e.do("POST", "/settings/embeddings/test", url.Values{"provider": {"other"}, "endpoint": {closed}, "model": {"m"}})
	mustContain(t, rec.Body.String(), "No se puede conectar")

	rec = e.do("POST", "/settings/embeddings/test", url.Values{"provider": {"ollama"}})
	mustContain(t, rec.Body.String(), "Indica el modelo")
}

func TestListModelsFillsTheModelSuggestions(t *testing.T) {
	api := ollamaAPI(t)
	api.models = map[string]any{"models": []map[string]any{{"name": "nomic-embed-text"}, {"name": "mxbai-embed-large"}}}
	e := newSettingsEnv(t)
	rec := e.do("POST", "/settings/embeddings/models", url.Values{"provider": {"ollama"}, "endpoint": {api.URL}})
	mustContain(t, rec.Body.String(), `<option value="mxbai-embed-large">`, `<option value="nomic-embed-text">`)

	oa := openaiAPI(t) // no /models
	rec = e.do("POST", "/settings/embeddings/models", url.Values{"provider": {"other"}, "endpoint": {oa.URL}})
	mustContain(t, rec.Body.String(), "no ofrece la lista")
	mustNotContain(t, rec.Body.String(), "<option")
}

func TestEmbeddingsPostsAreProtectedAgainstForeignOrigins(t *testing.T) {
	e := newSettingsEnv(t)
	for _, path := range []string{"/settings/embeddings", "/settings/embeddings/test", "/settings/embeddings/models"} {
		rec := e.do("POST", path, url.Values{"provider": {"none"}}, "Origin", "http://evil.example")
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s: status = %d, want 403", path, rec.Code)
		}
	}
}

func TestEachOptionKeepsItsOwnKey(t *testing.T) {
	e := newSettingsEnv(t)
	e.do("POST", "/settings/embeddings", url.Values{"provider": {"other"}, "endpoint": {"http://localhost:1234/v1"}, "model": {"m"}, "api_key": {"other_token_1111"}})

	// Switching to OpenAI must not reuse the other provider's token.
	rec := e.do("POST", "/settings/embeddings", url.Values{"provider": {"openai"}, "model": {"text-embedding-3-small"}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422 asking for an OpenAI key", rec.Code)
	}
	mustContain(t, rec.Body.String(), "Pega una clave")
	mustNotContain(t, e.do("GET", "/settings/embeddings/fields?provider=openai", nil).Body.String(), "1111")

	rec = e.do("POST", "/settings/embeddings", url.Values{"provider": {"openai"}, "model": {"text-embedding-3-small"}, "api_key": {"sk-openai-key-2222"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := e.lib.Config().Embeddings.APIKeyRef; got != "openai" {
		t.Errorf("api_key_ref = %q, want openai", got)
	}
	// Back to the other provider: its token is still there.
	mustContain(t, e.do("GET", "/settings/embeddings/fields?provider=other", nil).Body.String(), "1111")
}

func TestConnectionTestNeverEchoesTheProviderBodyEvenWithASavedKey(t *testing.T) {
	const saved = "saved-key-ECHOED-5678"
	echo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "bad request from "+r.Header.Get("Authorization"), http.StatusInternalServerError)
	}))
	t.Cleanup(echo.Close)
	e := newSettingsEnv(t)
	if err := e.lib.SaveCredential("openai-compatible", saved); err != nil {
		t.Fatal(err)
	}
	rec := e.do("POST", "/settings/embeddings/test", url.Values{"provider": {"other"}, "endpoint": {echo.URL}, "model": {"m"}})
	mustContain(t, rec.Body.String(), "ha respondido con un error")
	mustNotContain(t, rec.Body.String(), saved)
}

func TestNotFoundOnAnEditableEndpointAlsoPointsAtTheAddress(t *testing.T) {
	api := openaiAPI(t)
	api.setStatus(http.StatusNotFound)
	e := newSettingsEnv(t)
	rec := e.do("POST", "/settings/embeddings/test", url.Values{"provider": {"other"}, "endpoint": {api.URL + "/wrong"}, "model": {"m"}})
	mustContain(t, rec.Body.String(), "no conoce el modelo", "dirección")
}

func TestLeavingTheKeyBlankKeepsTheSavedOne(t *testing.T) {
	e := newSettingsEnv(t)
	form := func(model, key string) url.Values {
		return url.Values{"provider": {"openai"}, "model": {model}, "api_key": {key}}
	}
	e.do("POST", "/settings/embeddings", form("text-embedding-3-small", "first-key-1234"))
	rec := e.do("POST", "/settings/embeddings", form("text-embedding-3-large", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	if raw, _ := os.ReadFile(e.creds); !strings.Contains(string(raw), "first-key-1234") {
		t.Error("a blank key field must not erase the saved key")
	}
	if cfg := e.lib.Config(); cfg.Embeddings.Model != "text-embedding-3-large" || cfg.Embeddings.APIKeyRef != "openai" {
		t.Errorf("embeddings = %+v", cfg.Embeddings)
	}
}
