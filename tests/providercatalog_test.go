package tests

import (
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/dduyn/sparck/internal/library"
	"github.com/dduyn/sparck/internal/provider"
)

func TestTheCatalogPageListsExactlyTheCatalogProviders(t *testing.T) {
	body := newSettingsEnv(t).do("GET", "/settings/embeddings", nil).Body.String()
	var got, want []string
	for _, m := range regexp.MustCompile(`href="/settings/embeddings/([^"]+)"`).FindAllStringSubmatch(body, -1) {
		got = append(got, m[1])
	}
	for _, p := range library.Providers() {
		if p.Serves(library.ForEmbeddings) {
			want = append(want, p.ID)
		}
	}
	if strings.Join(got, ",") != "ollama,openai,other,none" || len(got) != len(want) {
		t.Errorf("cards = %v, catalog = %v", got, want)
	}
}

func TestThePresetFieldIsGoneAndAnUnknownProviderIsRejectedNextToTheProvider(t *testing.T) {
	e := newSettingsEnv(t)
	for name, form := range map[string]url.Values{
		"preset field":     {"preset": {"openai"}, "model": {"m"}, "api_key": {"k"}},
		"unknown provider": {"provider": {"cohere"}},
		"empty provider":   {"model": {"m"}},
	} {
		rec := e.do("POST", "/settings/embeddings", form)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s: status = %d, want 422", name, rec.Code)
		}
		mustContain(t, rec.Body.String(), `data-field="provider"`, "no es válida")
	}
	if _, err := os.Stat(e.cfgPath); !os.IsNotExist(err) {
		t.Errorf("nothing may be written, stat err = %v", err)
	}
}

func embeddingsErr(t *testing.T, err error) *library.EmbeddingsError {
	t.Helper()
	var ee *library.EmbeddingsError
	if !errors.As(err, &ee) {
		t.Fatalf("err = %v, want *EmbeddingsError", err)
	}
	return ee
}

func TestHandWrittenYAMLAndTheFormShareTheSameValidation(t *testing.T) {
	t.Setenv("EMPTY_KEY_VAR", "")
	creds := filepath.Join(t.TempDir(), "credentials.json")
	cases := []struct {
		name         string
		provider     string // catalog id the form would send
		cfg          library.EmbeddingsConfig
		field, code  string
		mentionsText string
		openField    string // what Open reports when it differs: a YAML cannot say "other" without an endpoint
	}{
		{"openai without endpoint and key", "openai", library.EmbeddingsConfig{Provider: "openai", Model: "m"}, "key", "required", "api_key_env", ""},
		{"other without endpoint", "other", library.EmbeddingsConfig{Provider: "openai", Model: "m"}, "endpoint", "required", "endpoint", "key"},
		{"missing model", "ollama", library.EmbeddingsConfig{Provider: "ollama", Endpoint: "http://x"}, "model", "required", "model", ""},
		{"empty key variable", "other", library.EmbeddingsConfig{Provider: "openai", Endpoint: "http://x", Model: "m", APIKeyEnv: "EMPTY_KEY_VAR"}, "key", "env-empty", "EMPTY_KEY_VAR", ""},
		{"credential not saved", "openai", library.EmbeddingsConfig{Provider: "openai", Model: "m", APIKeyRef: "nope"}, "key", "not-saved", "nope", ""},
		{"unknown adapter", "", library.EmbeddingsConfig{Provider: "cohere", Model: "m"}, "provider", "unknown", "cohere", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lib, err := openWithCredentials(t, creds, tc.cfg)
			if err == nil {
				lib.Close()
				t.Fatal("Open accepted the configuration")
			}
			openField := tc.openField
			if openField == "" {
				openField = tc.field
			}
			if ee := embeddingsErr(t, err); ee.Field != openField || ee.Code != tc.code || (tc.openField == "" && !strings.Contains(ee.Error(), tc.mentionsText)) {
				t.Errorf("Open: %q/%q %q, want %s/%s mentioning %q", ee.Field, ee.Code, ee.Error(), tc.field, tc.code, tc.mentionsText)
			}
			l := probeLib(t)
			ee := embeddingsErr(t, l.ValidateProvider(tc.provider, tc.cfg, ""))
			if tc.provider != "" && (ee.Field != tc.field || ee.Code != tc.code) {
				t.Errorf("ValidateProvider: %s/%s, want %s/%s", ee.Field, ee.Code, tc.field, tc.code)
			}
			if tc.provider == "" {
				ee = embeddingsErr(t, l.ValidateEmbeddings(tc.cfg, ""))
			}
			if ee.Field != tc.field && tc.code != "not-saved" {
				t.Errorf("facade field = %s, want %s", ee.Field, tc.field)
			}
		})
	}
}

func TestTheFormReportsTheSameCodesAsTheFacade(t *testing.T) {
	t.Setenv("EMPTY_KEY_VAR", "")
	e := newSettingsEnv(t)
	cases := []struct {
		name string
		form url.Values
		want string
	}{
		{"model", url.Values{"provider": {"ollama"}}, `data-field="model" data-code="required"`},
		{"endpoint", url.Values{"provider": {"other"}, "model": {"m"}}, `data-field="endpoint" data-code="required"`},
		{"key", url.Values{"provider": {"openai"}, "model": {"m"}}, `data-field="key" data-code="required"`},
		{"empty variable", url.Values{"provider": {"openai"}, "model": {"m"}, "api_key_env": {"EMPTY_KEY_VAR"}}, `data-field="key" data-code="env-empty"`},
	}
	for _, tc := range cases {
		rec := e.do("POST", "/settings/embeddings", tc.form)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s: status = %d", tc.name, rec.Code)
		}
		mustContain(t, rec.Body.String(), tc.want)
	}
}

func TestTheKeyPriorityIsTheSameWhenSavingTestingAndOpening(t *testing.T) {
	api := openaiAPI(t)
	api.models = map[string]any{"data": []map[string]any{{"id": "m"}}}
	e := newSettingsEnv(t)
	if err := e.lib.SaveCredential("openai-compatible", "saved-key"); err != nil {
		t.Fatal(err)
	}
	form := url.Values{"provider": {"other"}, "endpoint": {api.URL}, "model": {"m"}, "api_key": {"typed-key"}, "api_key_env": {"PRIORITY_KEY"}}
	lastAuth := func() string {
		_, auths, _ := api.requests()
		return auths[len(auths)-1]
	}
	t.Setenv("PRIORITY_KEY", "env-key")
	e.do("POST", "/settings/embeddings/test", form)
	if got := lastAuth(); got != "Bearer env-key" {
		t.Errorf("test with env: %q", got)
	}
	t.Setenv("PRIORITY_KEY", "")
	e.do("POST", "/settings/embeddings/test", form)
	if got := lastAuth(); got != "Bearer typed-key" {
		t.Errorf("test with typed key: %q", got)
	}
	form.Del("api_key")
	e.do("POST", "/settings/embeddings/test", form)
	if got := lastAuth(); got != "Bearer saved-key" {
		t.Errorf("test with saved key: %q", got)
	}
	// Opening with the saved configuration uses the same order.
	t.Setenv("PRIORITY_KEY", "env-key")
	if rec := e.do("POST", "/settings/embeddings", form); rec.Code != http.StatusOK {
		t.Fatalf("save: %d %s", rec.Code, rec.Body.String())
	}
	waitEmbeddings(t, e.lib)
	if _, err := e.lib.EmbeddingModels(t.Context(), e.lib.Config().Embeddings, ""); err != nil {
		t.Fatal(err)
	}
	if got := lastAuth(); got != "Bearer env-key" {
		t.Errorf("open/list with env: %q", got)
	}
}

func TestAProviderAddedToTheCatalogNeedsNoOtherChange(t *testing.T) {
	saved := provider.Catalog
	t.Cleanup(func() { provider.Catalog = saved })
	provider.Catalog = append(append([]provider.Provider(nil), saved...), provider.Provider{
		ID: "acme", Adapter: "openai", DefaultEndpoint: "https://acme.example/v1",
		AsksKey: true, KeyRequired: true, Credential: "acme", DefaultModel: "acme-embed",
	})
	e := newSettingsEnv(t)

	mustContain(t, e.do("GET", "/settings/embeddings", nil).Body.String(), `href="/settings/embeddings/acme"`)
	detail := e.do("GET", "/settings/embeddings/acme", nil).Body.String()
	mustContain(t, detail, `name="api_key"`, `name="model"`, "acme-embed")
	mustNotContain(t, detail, `name="endpoint"`)

	rec := e.do("POST", "/settings/embeddings", url.Values{"provider": {"acme"}, "model": {"m"}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422 asking for the key", rec.Code)
	}
	mustContain(t, rec.Body.String(), `data-field="key" data-code="required"`)

	rec = e.do("POST", "/settings/embeddings", url.Values{"provider": {"acme"}, "model": {"m"}, "api_key": {"acme-key-1234"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	if got := e.lib.Config().Embeddings; got.Endpoint != "https://acme.example/v1" || got.APIKeyRef != "acme" {
		t.Errorf("saved = %+v", got)
	}
	mustContain(t, e.do("GET", "/settings/embeddings", nil).Body.String(), `class="provider-card current" href="/settings/embeddings/acme"`)
}

func TestAnExistingYAMLOfEachProviderShowsTheRightProvider(t *testing.T) {
	cases := map[string]library.EmbeddingsConfig{
		"none":   {Provider: "none"},
		"openai": {Provider: "openai", Model: "text-embedding-3-small", APIKeyEnv: "SOME_KEY"},
		"ollama": {Provider: "ollama", Endpoint: "http://localhost:11434", Model: "nomic-embed-text"},
		"other":  {Provider: "openai", Endpoint: "http://localhost:1234/v1", Model: "m"},
	}
	t.Setenv("SOME_KEY", "k")
	for want, emb := range cases {
		e := newSettingsEnv(t)
		cfg := e.lib.Config()
		emb.BatchSize = 32
		cfg.Embeddings = emb
		if _, err := e.lib.Reconfigure(t.Context(), cfg); err != nil {
			t.Fatalf("%s: %v", want, err)
		}
		mustContain(t, e.do("GET", "/settings/embeddings", nil).Body.String(), `class="provider-card current" href="/settings/embeddings/`+want+`"`)
	}
}
