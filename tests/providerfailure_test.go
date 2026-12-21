package tests

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/dduyn/sparck/internal/library"
)

// failingStatus opens a library on cfg, lets its embedding round fail and
// returns Status and the body of GET /status.
func failingStatus(t *testing.T, cfg library.EmbeddingsConfig) (library.EmbeddingsStatus, string) {
	t.Helper()
	lib, err := openProvider(t, cfg)
	if err != nil {
		t.Fatal(err)
	}
	mustIndex(t, lib)
	_ = lib.WaitEmbeddings(t.Context())
	return status(t, lib).Embeddings, serve(t, lib)("GET", "/status").Body.String()
}

func probeBody(t *testing.T, form url.Values) string {
	t.Helper()
	return newSettingsEnv(t).do("POST", "/settings/embeddings/test", form).Body.String()
}

func TestStatusExposesTheClassifiedCauseAndProviderNotAPhrase(t *testing.T) {
	cases := map[string]struct {
		cfg    func(t *testing.T) library.EmbeddingsConfig
		cause  library.Cause
		wantID string
	}{
		"ollama down": {func(t *testing.T) library.EmbeddingsConfig {
			api := ollamaAPI(t)
			api.Close()
			return library.EmbeddingsConfig{Provider: "ollama", Endpoint: api.URL, Model: "m"}
		}, library.CauseUnreachable, "ollama"},
		"key rejected": {func(t *testing.T) library.EmbeddingsConfig {
			api := openaiAPI(t)
			api.setStatus(http.StatusForbidden)
			t.Setenv("FAILURE_KEY", "k")
			return library.EmbeddingsConfig{Provider: "openai", Endpoint: api.URL, Model: "m", APIKeyEnv: "FAILURE_KEY"}
		}, library.CauseUnauthorized, "other"},
		"unknown model": {func(t *testing.T) library.EmbeddingsConfig {
			api := ollamaAPI(t)
			api.setStatus(http.StatusNotFound)
			return library.EmbeddingsConfig{Provider: "ollama", Endpoint: api.URL, Model: "m"}
		}, library.CauseModelNotFound, "ollama"},
		"other failure": {func(t *testing.T) library.EmbeddingsConfig {
			api := ollamaAPI(t)
			api.setStatus(http.StatusInternalServerError)
			return library.EmbeddingsConfig{Provider: "ollama", Endpoint: api.URL, Model: "m"}
		}, library.CauseOther, "ollama"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			es, _ := failingStatus(t, c.cfg(t))
			if es.Cause != c.cause || es.Provider != c.wantID {
				t.Errorf("Cause, Provider = %q, %q; want %q, %q", es.Cause, es.Provider, c.cause, c.wantID)
			}
		})
	}
}

func TestStatusHasNoCauseWhileTheProviderWorks(t *testing.T) {
	lib := openSemantic(t, "speckit", newFake("fake-v1"))
	waitEmbeddings(t, lib)
	if es := status(t, lib).Embeddings; es.Cause != "" {
		t.Errorf("Cause = %q, want none", es.Cause)
	}
}

func TestOllamaDownPointsToOllamaDotComInStatusAndConnectionTest(t *testing.T) {
	api := ollamaAPI(t)
	api.Close()
	_, st := failingStatus(t, library.EmbeddingsConfig{Provider: "ollama", Endpoint: api.URL, Model: "nomic"})
	probe := probeBody(t, url.Values{"provider": {"ollama"}, "endpoint": {api.URL}, "model": {"nomic"}})

	mustContain(t, st, "ollama.com")
	mustContain(t, probe, "ollama.com")
}

func TestOllamaWithoutTheModelGivesThePullCommandInStatusAndConnectionTest(t *testing.T) {
	api := ollamaAPI(t)
	api.setStatus(http.StatusNotFound)
	_, st := failingStatus(t, library.EmbeddingsConfig{Provider: "ollama", Endpoint: api.URL, Model: "mxbai-embed-large"})
	probe := probeBody(t, url.Values{"provider": {"ollama"}, "endpoint": {api.URL}, "model": {"mxbai-embed-large"}})

	mustContain(t, st, "ollama pull mxbai-embed-large")
	mustContain(t, probe, "ollama pull mxbai-embed-large")
}

func TestRejectedKeyGivesTheKeyHelpInStatusAndConnectionTest(t *testing.T) {
	for _, code := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		api := openaiAPI(t)
		api.setStatus(code)
		t.Setenv("FAILURE_KEY", "k")
		_, st := failingStatus(t, library.EmbeddingsConfig{Provider: "openai", Endpoint: api.URL, Model: "m", APIKeyEnv: "FAILURE_KEY"})
		probe := probeBody(t, url.Values{"provider": {"other"}, "endpoint": {api.URL}, "model": {"m"}, "api_key": {"k"}})

		mustContain(t, st, "rechaza la clave", "caducidad")
		mustContain(t, probe, "rechaza la clave", "caducidad")
	}
}

func TestOtherCompatibleWithAnUnknownModelAlsoSuggestsCheckingTheAddress(t *testing.T) {
	api := openaiAPI(t)
	api.setStatus(http.StatusNotFound)
	t.Setenv("FAILURE_KEY", "k")
	_, st := failingStatus(t, library.EmbeddingsConfig{Provider: "openai", Endpoint: api.URL, Model: "m", APIKeyEnv: "FAILURE_KEY"})
	probe := probeBody(t, url.Values{"provider": {"other"}, "endpoint": {api.URL}, "model": {"m"}, "api_key": {"k"}})

	mustContain(t, st, "revisa la dirección")
	mustContain(t, probe, "revisa la dirección")
}

func TestOllamaWithAnUnknownModelDoesNotBlameTheAddressOrAKey(t *testing.T) {
	api := ollamaAPI(t)
	api.setStatus(http.StatusNotFound)
	_, st := failingStatus(t, library.EmbeddingsConfig{Provider: "ollama", Endpoint: api.URL, Model: "m"})

	mustNotContain(t, st, "clave")
}

func TestEveryProviderWithAnAdapterHasHelpForEveryCause(t *testing.T) {
	causes := []library.Cause{library.CauseUnreachable, library.CauseUnauthorized, library.CauseModelNotFound, library.CauseOther}
	for _, p := range library.Providers() {
		if p.Adapter == "none" {
			continue
		}
		for _, c := range causes {
			if p.HelpFor(c, "m") == "" {
				t.Errorf("provider %q has no help for cause %q", p.ID, c)
			}
		}
	}
}
