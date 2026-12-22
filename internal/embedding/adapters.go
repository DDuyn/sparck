package embedding

import (
	"context"
	"fmt"

	"github.com/dduyn/sparck/internal/provider"
)

// ollama habla con la API /api/embed de Ollama.
type ollama struct {
	client     provider.Client
	url, model string
}

func newOllama(s provider.Settings) *ollama {
	url := provider.BaseURL(s.Endpoint, provider.OllamaEndpoint) + "/api/embed"
	return &ollama{client: provider.Client{Section: s.Section}, url: url, model: s.Model}
}

func (o *ollama) Model() string { return o.model }

func (o *ollama) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	var resp struct {
		Embeddings [][]float32 `json:"embeddings"`
	}
	if err := o.client.PostJSON(ctx, o.url, map[string]any{"model": o.model, "input": texts}, &resp); err != nil {
		return nil, err
	}
	if len(resp.Embeddings) != len(texts) {
		return nil, fmt.Errorf("embeddings: ollama returned %d vectors for %d texts", len(resp.Embeddings), len(texts))
	}
	return resp.Embeddings, nil
}

// openAI habla con la API /embeddings de OpenAI y de los servidores compatibles
// (Azure OpenAI, LM Studio…).
type openAI struct {
	client     provider.Client
	url, model string
}

func newOpenAI(s provider.Settings) *openAI {
	url := provider.BaseURL(s.Endpoint, provider.OpenAIEndpoint) + "/embeddings"
	return &openAI{client: provider.Client{Section: s.Section, APIKey: s.APIKey}, url: url, model: s.Model}
}

func (o *openAI) Model() string { return o.model }

func (o *openAI) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	var resp struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := o.client.PostJSON(ctx, o.url, map[string]any{"model": o.model, "input": texts}, &resp); err != nil {
		return nil, err
	}
	if len(resp.Data) != len(texts) {
		return nil, fmt.Errorf("embeddings: provider returned %d vectors for %d texts", len(resp.Data), len(texts))
	}
	out := make([][]float32, len(texts))
	for _, d := range resp.Data {
		if d.Index < 0 || d.Index >= len(out) || out[d.Index] != nil {
			return nil, fmt.Errorf("embeddings: provider returned an invalid vector index %d", d.Index)
		}
		out[d.Index] = d.Embedding
	}
	return out, nil
}
