package tests

import (
	"errors"
	"net/http"
	"reflect"
	"testing"

	"github.com/dduyn/sparck/internal/library"
)

func probeLib(t *testing.T) *library.Library {
	t.Helper()
	lib, err := library.Open(library.Config{Index: library.IndexConfig{Path: t.TempDir() + "/i.db"}},
		library.WithCredentialsFile(t.TempDir()+"/credentials.json"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lib.Close() })
	return lib
}

func TestTestEmbeddingsEmbedsAShortTextWithTheGivenKey(t *testing.T) {
	for name, tc := range map[string]struct {
		api func(*testing.T) *providerAPI
		cfg func(url string) library.EmbeddingsConfig
		key string
	}{
		"ollama": {ollamaAPI, func(u string) library.EmbeddingsConfig {
			return library.EmbeddingsConfig{Provider: "ollama", Endpoint: u, Model: "nomic"}
		}, ""},
		"openai": {openaiAPI, func(u string) library.EmbeddingsConfig {
			return library.EmbeddingsConfig{Provider: "openai", Endpoint: u, Model: "m"}
		}, "typed-key"},
	} {
		t.Run(name, func(t *testing.T) {
			api := tc.api(t)
			if err := probeLib(t).TestEmbeddings(t.Context(), tc.cfg(api.URL), tc.key); err != nil {
				t.Fatalf("TestEmbeddings: %v", err)
			}
			paths, auths, bodies := api.requests()
			if len(paths) != 1 || len(bodies[0]["input"].([]any)) != 1 {
				t.Errorf("want one request with one short text, got %v %v", paths, bodies)
			}
			if tc.key != "" && auths[0] != "Bearer "+tc.key {
				t.Errorf("Authorization = %q", auths[0])
			}
		})
	}
}

func TestTestEmbeddingsExplainsWhyItFails(t *testing.T) {
	cfgFor := func(u string) library.EmbeddingsConfig {
		return library.EmbeddingsConfig{Provider: "openai", Endpoint: u, Model: "m"}
	}
	cases := map[string]struct {
		status int
		want   error
	}{
		"invalid key":    {http.StatusUnauthorized, library.ErrUnauthorized},
		"forbidden key":  {http.StatusForbidden, library.ErrUnauthorized},
		"unknown model":  {http.StatusNotFound, library.ErrModelNotFound},
		"other failures": {http.StatusInternalServerError, nil},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			api := openaiAPI(t)
			api.setStatus(tc.status)
			err := probeLib(t).TestEmbeddings(t.Context(), cfgFor(api.URL), "k")
			if err == nil {
				t.Fatal("expected an error")
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Errorf("error = %v, want %v", err, tc.want)
			}
			if tc.want == nil && (errors.Is(err, library.ErrUnauthorized) || errors.Is(err, library.ErrModelNotFound) || errors.Is(err, library.ErrUnreachable)) {
				t.Errorf("error = %v should not be classified", err)
			}
		})
	}
	t.Run("unreachable", func(t *testing.T) {
		api := openaiAPI(t)
		url := api.URL
		api.Close()
		if err := probeLib(t).TestEmbeddings(t.Context(), cfgFor(url), "k"); !errors.Is(err, library.ErrUnreachable) {
			t.Errorf("error = %v, want ErrUnreachable", err)
		}
	})
	t.Run("provider none", func(t *testing.T) {
		if err := probeLib(t).TestEmbeddings(t.Context(), library.EmbeddingsConfig{Provider: "none"}, ""); err == nil {
			t.Error("testing 'none' should fail: there is nothing to test")
		}
	})
}

func TestEmbeddingModelsListsWhatTheProviderOffers(t *testing.T) {
	t.Run("ollama installed models", func(t *testing.T) {
		api := ollamaAPI(t)
		api.models = map[string]any{"models": []map[string]any{{"name": "nomic-embed-text:latest"}, {"name": "llama3"}}}
		got, err := probeLib(t).EmbeddingModels(t.Context(), library.EmbeddingsConfig{Provider: "ollama", Endpoint: api.URL}, "")
		if err != nil || !reflect.DeepEqual(got, []string{"llama3", "nomic-embed-text:latest"}) {
			t.Errorf("models = %v, %v", got, err)
		}
		if paths, _, _ := api.requests(); paths[0] != "GET /api/tags" {
			t.Errorf("request = %q", paths[0])
		}
	})
	t.Run("openai-compatible /models", func(t *testing.T) {
		api := openaiAPI(t)
		api.models = map[string]any{"data": []map[string]any{{"id": "text-embedding-3-small"}, {"id": "gpt-4o"}}}
		got, err := probeLib(t).EmbeddingModels(t.Context(), library.EmbeddingsConfig{Provider: "openai", Endpoint: api.URL}, "k")
		if err != nil || !reflect.DeepEqual(got, []string{"gpt-4o", "text-embedding-3-small"}) {
			t.Errorf("models = %v, %v", got, err)
		}
		if _, auths, _ := api.requests(); auths[0] != "Bearer k" {
			t.Errorf("Authorization = %q", auths[0])
		}
	})
	t.Run("a server without /models does not offer the listing", func(t *testing.T) {
		api := openaiAPI(t)
		_, err := probeLib(t).EmbeddingModels(t.Context(), library.EmbeddingsConfig{Provider: "openai", Endpoint: api.URL}, "")
		if !errors.Is(err, library.ErrNoModelList) {
			t.Errorf("error = %v, want ErrNoModelList", err)
		}
	})
	t.Run("GitHub Models and 'none' never offer it", func(t *testing.T) {
		if library.CanListModels(library.EmbeddingsConfig{Provider: "openai", Endpoint: "https://models.github.ai/inference"}) {
			t.Error("GitHub Models has no /models under its inference endpoint")
		}
		if library.CanListModels(library.EmbeddingsConfig{Provider: "none"}) {
			t.Error("'none' has nothing to list")
		}
		for _, c := range []library.EmbeddingsConfig{{Provider: "ollama"}, {Provider: "openai"}, {Provider: "openai", Endpoint: "http://localhost:1234/v1"}} {
			if !library.CanListModels(c) {
				t.Errorf("%+v should offer the listing", c)
			}
		}
	})
}

func TestTestEmbeddingsUsesTheKeyThatSavingWouldUse(t *testing.T) {
	t.Setenv("TEST_PROBE_KEY", "from-env")
	api := openaiAPI(t)
	cfg := library.EmbeddingsConfig{Provider: "openai", Endpoint: api.URL, Model: "m", APIKeyEnv: "TEST_PROBE_KEY"}
	if err := probeLib(t).TestEmbeddings(t.Context(), cfg, "typed-key"); err != nil {
		t.Fatal(err)
	}
	if _, auths, _ := api.requests(); auths[0] != "Bearer from-env" {
		t.Errorf("Authorization = %q: the environment variable wins, as it will once saved", auths[0])
	}
}
