package embedding

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	defaultOllamaEndpoint = "http://localhost:11434"
	defaultOpenAIEndpoint = "https://api.openai.com/v1"
)

var httpClient = &http.Client{Timeout: 2 * time.Minute}

// postJSON envía body como JSON y decodifica la respuesta en out. Cualquier
// estado que no sea 2xx es un error que incluye el código y el arranque del
// cuerpo, para que la búsqueda degrade a texto y el estado lo muestre.
func postJSON(ctx context.Context, url, apiKey string, body, out any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("embeddings: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("embeddings: %s returned HTTP %d: %s", url, resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("embeddings: decode response from %s: %w", url, err)
	}
	return nil
}

func baseURL(endpoint, def string) string {
	if endpoint == "" {
		endpoint = def
	}
	return strings.TrimRight(endpoint, "/")
}

// ollama habla con la API /api/embed de Ollama.
type ollama struct{ url, model string }

func newOllama(s Settings) *ollama {
	return &ollama{url: baseURL(s.Endpoint, defaultOllamaEndpoint) + "/api/embed", model: s.Model}
}

func (o *ollama) Model() string { return o.model }

func (o *ollama) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	var resp struct {
		Embeddings [][]float32 `json:"embeddings"`
	}
	if err := postJSON(ctx, o.url, "", map[string]any{"model": o.model, "input": texts}, &resp); err != nil {
		return nil, err
	}
	if len(resp.Embeddings) != len(texts) {
		return nil, fmt.Errorf("embeddings: ollama returned %d vectors for %d texts", len(resp.Embeddings), len(texts))
	}
	return resp.Embeddings, nil
}

// openAI habla con la API /embeddings de OpenAI y de los servidores compatibles
// (Azure OpenAI, LM Studio, GitHub Models…).
type openAI struct{ url, model, key string }

func newOpenAI(s Settings) *openAI {
	return &openAI{url: baseURL(s.Endpoint, defaultOpenAIEndpoint) + "/embeddings", model: s.Model, key: s.APIKey}
}

func (o *openAI) Model() string { return o.model }

func (o *openAI) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	var resp struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := postJSON(ctx, o.url, o.key, map[string]any{"model": o.model, "input": texts}, &resp); err != nil {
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
