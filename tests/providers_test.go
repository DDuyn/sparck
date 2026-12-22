package tests

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/dduyn/sparck/internal/library"
)

// providerAPI simulates an embeddings HTTP API (Ollama or OpenAI-compatible)
// using the same concept vectors as the fake embedder.
type providerAPI struct {
	*httptest.Server
	mu      sync.Mutex
	paths   []string
	auths   []string
	bodies  []map[string]any
	status  int // non-zero: every request fails with it
	respond func(inputs []string) any
	// models is the body of the model listing (GET); nil answers 404.
	models any
	// gate, if set, holds every embedding request until it is closed.
	gate chan struct{}
}

func newProviderAPI(t *testing.T, respond func(inputs []string) any) *providerAPI {
	t.Helper()
	p := &providerAPI{respond: respond}
	p.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		p.mu.Lock()
		p.paths = append(p.paths, r.Method+" "+r.URL.Path)
		p.auths = append(p.auths, r.Header.Get("Authorization"))
		p.bodies = append(p.bodies, body)
		status := p.status
		p.mu.Unlock()
		if status != 0 {
			http.Error(w, "boom", status)
			return
		}
		if r.Method == http.MethodGet {
			p.mu.Lock()
			models := p.models
			p.mu.Unlock()
			if models == nil {
				http.NotFound(w, r)
				return
			}
			_ = json.NewEncoder(w).Encode(models)
			return
		}
		if p.gate != nil {
			select {
			case <-p.gate:
			case <-r.Context().Done():
				return
			}
		}
		var inputs []string
		if raw, ok := body["input"].([]any); ok {
			for _, s := range raw {
				inputs = append(inputs, s.(string))
			}
		}
		_ = json.NewEncoder(w).Encode(p.respond(inputs))
	}))
	t.Cleanup(p.Close)
	return p
}

func (p *providerAPI) setStatus(code int) {
	p.mu.Lock()
	p.status = code
	p.mu.Unlock()
}

func (p *providerAPI) requests() (paths, auths []string, bodies []map[string]any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.paths...), append([]string(nil), p.auths...), append([]map[string]any(nil), p.bodies...)
}

func conceptVectors(inputs []string) [][]float32 {
	f := newFake("x")
	out, _ := f.Embed(nil, inputs)
	return out
}

func ollamaAPI(t *testing.T) *providerAPI {
	return newProviderAPI(t, func(inputs []string) any {
		return map[string]any{"embeddings": conceptVectors(inputs)}
	})
}

func openaiAPI(t *testing.T) *providerAPI {
	return newProviderAPI(t, func(inputs []string) any {
		vecs := conceptVectors(inputs)
		data := make([]map[string]any, len(vecs))
		// Out of order on purpose: clients must honour "index".
		for i := range vecs {
			j := len(vecs) - 1 - i
			data[i] = map[string]any{"index": j, "embedding": vecs[j]}
		}
		return map[string]any{"data": data}
	})
}

func openProvider(t *testing.T, emb library.EmbeddingsConfig) (*library.Library, error) {
	t.Helper()
	src, _ := filepath.Abs(filepath.Join("testdata", "speckit"))
	lib, err := library.Open(library.Config{
		Index:      library.IndexConfig{Path: filepath.Join(t.TempDir(), "i.db")},
		Sources:    []library.SourceConfig{{Name: "kit", Path: src}},
		Embeddings: emb,
	})
	if err == nil {
		t.Cleanup(func() { lib.Close() })
	}
	return lib, err
}

func TestOllamaProviderEmbedsInBatchesAndSearchesSemantically(t *testing.T) {
	api := ollamaAPI(t)
	lib, err := openProvider(t, library.EmbeddingsConfig{Provider: "ollama", Endpoint: api.URL, Model: "nomic", BatchSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	mustIndex(t, lib)
	waitEmbeddings(t, lib)

	paths, _, bodies := api.requests()
	for _, p := range paths {
		if p != "POST /api/embed" {
			t.Fatalf("unexpected request %q", p)
		}
	}
	if len(paths) < 2 {
		t.Fatalf("expected several batched requests, got %d", len(paths))
	}
	for _, b := range bodies {
		if b["model"] != "nomic" {
			t.Errorf("model = %v", b["model"])
		}
		if n := len(b["input"].([]any)); n > 2 {
			t.Errorf("batch of %d texts, batch_size is 2", n)
		}
	}
	if got := searchPaths(t, lib, "dinero"); !reflect.DeepEqual(got, []string{facturacion}) {
		t.Fatalf("Search(dinero) = %v", got)
	}
	if st := status(t, lib); st.Embeddings.Model != "nomic" || st.Embeddings.Pending != 0 {
		t.Errorf("status = %+v", st.Embeddings)
	}
}

func TestOpenAIProviderSendsTheKeyFromTheEnvironmentAndHonoursIndexOrder(t *testing.T) {
	t.Setenv("TEST_EMBED_KEY", "s3cret")
	api := openaiAPI(t)
	lib, err := openProvider(t, library.EmbeddingsConfig{Provider: "openai", Endpoint: api.URL + "/v1", Model: "text-embedding-3-small", APIKeyEnv: "TEST_EMBED_KEY"})
	if err != nil {
		t.Fatal(err)
	}
	mustIndex(t, lib)
	waitEmbeddings(t, lib)

	paths, auths, bodies := api.requests()
	if paths[0] != "POST /v1/embeddings" {
		t.Errorf("path = %q", paths[0])
	}
	for _, a := range auths {
		if a != "Bearer s3cret" {
			t.Errorf("Authorization = %q", a)
		}
	}
	if bodies[0]["model"] != "text-embedding-3-small" {
		t.Errorf("model = %v", bodies[0]["model"])
	}
	// Reordered responses would break this: the vector must match its text.
	if got := searchPaths(t, lib, "dinero"); !reflect.DeepEqual(got, []string{facturacion}) {
		t.Fatalf("Search(dinero) = %v", got)
	}
}

func TestOpenAICompatibleServerWithoutKeyNeedsNoAuthorization(t *testing.T) {
	api := openaiAPI(t)
	lib, err := openProvider(t, library.EmbeddingsConfig{Provider: "openai", Endpoint: api.URL, Model: "local"})
	if err != nil {
		t.Fatal(err)
	}
	mustIndex(t, lib)
	waitEmbeddings(t, lib)

	paths, auths, _ := api.requests()
	if paths[0] != "POST /embeddings" || auths[0] != "" {
		t.Errorf("request = %q auth %q", paths[0], auths[0])
	}
}

func TestOpenRejectsBadProviderConfig(t *testing.T) {
	t.Setenv("EMPTY_EMBED_KEY", "")
	cases := []struct {
		name    string
		cfg     library.EmbeddingsConfig
		wantMsg string
	}{
		{"unknown provider", library.EmbeddingsConfig{Provider: "cohere", Model: "m"}, "unknown provider"},
		{"key variable is empty", library.EmbeddingsConfig{Provider: "openai", Endpoint: "http://x", Model: "m", APIKeyEnv: "EMPTY_EMBED_KEY"}, "EMPTY_EMBED_KEY"},
		{"key variable is unset", library.EmbeddingsConfig{Provider: "openai", Endpoint: "http://x", Model: "m", APIKeyEnv: "UNSET_EMBED_KEY_XYZ"}, "UNSET_EMBED_KEY_XYZ"},
		{"OpenAI itself needs a key", library.EmbeddingsConfig{Provider: "openai", Model: "m"}, "api_key_env"},
		{"model is required", library.EmbeddingsConfig{Provider: "ollama", Endpoint: "http://x"}, "model"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := openProvider(t, tc.cfg); err == nil || !strings.Contains(err.Error(), tc.wantMsg) {
				t.Fatalf("error = %v, want mention of %q", err, tc.wantMsg)
			}
		})
	}
}

func TestProviderHTTPErrorsDegradeSearchToTextAndAreReported(t *testing.T) {
	for name, mk := range map[string]struct {
		api      func(*testing.T) *providerAPI
		provider string
	}{"ollama": {ollamaAPI, "ollama"}, "openai": {openaiAPI, "openai"}} {
		t.Run(name, func(t *testing.T) {
			api := mk.api(t)
			api.setStatus(http.StatusInternalServerError)
			lib, err := openProvider(t, library.EmbeddingsConfig{Provider: mk.provider, Endpoint: api.URL, Model: "m"})
			if err != nil {
				t.Fatal(err)
			}
			mustIndex(t, lib)
			if err := lib.WaitEmbeddings(t.Context()); err == nil || !strings.Contains(err.Error(), "500") {
				t.Fatalf("WaitEmbeddings error = %v, want one mentioning the HTTP status", err)
			}
			if st := status(t, lib); st.Embeddings.Cause == "" || st.Embeddings.Pending == 0 {
				t.Errorf("status = %+v", st.Embeddings)
			}
			// Text search keeps working.
			if got := searchPaths(t, lib, "cobros"); len(got) == 0 {
				t.Error("text search returned nothing while the provider is down")
			}
			// And recovers once the provider is back.
			api.setStatus(0)
			mustIndex(t, lib)
			waitEmbeddings(t, lib)
			if got := searchPaths(t, lib, "dinero"); !reflect.DeepEqual(got, []string{facturacion}) {
				t.Fatalf("after recovery Search(dinero) = %v", got)
			}
		})
	}
}
