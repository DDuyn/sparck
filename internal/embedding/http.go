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
	// OllamaEndpoint y OpenAIEndpoint son los endpoints por defecto de sus
	// adaptadores: la única fuente, también para la interfaz.
	OllamaEndpoint = "http://localhost:11434"
	OpenAIEndpoint = "https://api.openai.com/v1"
)

var httpClient = &http.Client{Timeout: 2 * time.Minute}

// httpError es una respuesta que no es 2xx. Se reconoce como ErrUnauthorized o
// ErrModelNotFound según el estado.
type httpError struct {
	Status int
	msg    string
}

func (e *httpError) Error() string { return e.msg }

func (e *httpError) Is(target error) bool {
	switch target {
	case ErrUnauthorized:
		return e.Status == http.StatusUnauthorized || e.Status == http.StatusForbidden
	case ErrModelNotFound:
		return e.Status == http.StatusNotFound || (e.Status == http.StatusBadRequest && strings.Contains(strings.ToLower(e.msg), "model"))
	}
	return false
}

// unreachableError es un fallo de red: sin conexión, DNS, rechazo o tiempo agotado.
type unreachableError struct{ err error }

func (e *unreachableError) Error() string        { return "embeddings: " + e.err.Error() }
func (e *unreachableError) Unwrap() error        { return e.err }
func (e *unreachableError) Is(target error) bool { return target == ErrUnreachable }

// postJSON envía body como JSON y decodifica la respuesta en out. Cualquier
// estado que no sea 2xx es un error que incluye el código y el arranque del
// cuerpo, para que la búsqueda degrade a texto y el estado lo muestre.
func postJSON(ctx context.Context, url, apiKey string, body, out any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	return doJSON(ctx, http.MethodPost, url, apiKey, bytes.NewReader(raw), out)
}

// getJSON pide url y decodifica la respuesta en out (ver postJSON).
func getJSON(ctx context.Context, url, apiKey string, out any) error {
	return doJSON(ctx, http.MethodGet, url, apiKey, nil, out)
}

func doJSON(ctx context.Context, method, url, apiKey string, body io.Reader, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return &unreachableError{err}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return &httpError{Status: resp.StatusCode, msg: fmt.Sprintf("embeddings: %s returned HTTP %d: %s", url, resp.StatusCode, strings.TrimSpace(string(msg)))}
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
type ollama struct{ base, url, model string }

func newOllama(s Settings) *ollama {
	base := baseURL(s.Endpoint, OllamaEndpoint)
	return &ollama{base: base, url: base + "/api/embed", model: s.Model}
}

func (o *ollama) Model() string { return o.model }

// Models devuelve los modelos instalados (GET /api/tags).
func (o *ollama) Models(ctx context.Context) ([]string, error) {
	var resp struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := getJSON(ctx, o.base+"/api/tags", "", &resp); err != nil {
		return nil, err
	}
	var out []string
	for _, m := range resp.Models {
		out = append(out, m.Name)
	}
	return out, nil
}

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
type openAI struct{ base, url, model, key string }

func newOpenAI(s Settings) *openAI {
	base := baseURL(s.Endpoint, OpenAIEndpoint)
	return &openAI{base: base, url: base + "/embeddings", model: s.Model, key: s.APIKey}
}

func (o *openAI) Model() string { return o.model }

// Models devuelve los modelos que publica el servidor (GET /models), si lo hace.
func (o *openAI) Models(ctx context.Context) ([]string, error) {
	var resp struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := getJSON(ctx, o.base+"/models", o.key, &resp); err != nil {
		return nil, err
	}
	var out []string
	for _, m := range resp.Data {
		out = append(out, m.ID)
	}
	return out, nil
}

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
