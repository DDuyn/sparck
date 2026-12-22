package provider

import (
	"context"
	"errors"
	"sort"
)

// CanListModels indica si el Proveedor de s ofrece listar sus modelos; si no,
// la interfaz oculta el control.
func CanListModels(s Settings) bool {
	p, ok := ProviderOf(s.Adapter, s.Endpoint)
	return ok && p.CanList
}

// Models lista los modelos del Proveedor, ordenados. Devuelve ErrNoModelList si
// el Proveedor no lo ofrece.
func Models(ctx context.Context, s Settings) ([]string, error) {
	if !CanListModels(s) {
		return nil, ErrNoModelList
	}
	var list func(context.Context, Settings) ([]string, error)
	switch s.Adapter {
	case "ollama":
		list = listOllama
	case "openai":
		list = listOpenAI
	case "copilot":
		list = listCopilot
	}
	models, err := list(ctx, s)
	var he *httpError
	if errors.As(err, &he) && (he.Status == 404 || he.Status == 405 || he.Status == 501) {
		return nil, ErrNoModelList
	}
	if err != nil {
		return nil, err
	}
	sort.Strings(models)
	return models, nil
}

// listOllama devuelve los modelos instalados (GET /api/tags).
func listOllama(ctx context.Context, s Settings) ([]string, error) {
	var resp struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	c := Client{Section: s.Section}
	if err := c.GetJSON(ctx, BaseURL(s.Endpoint, OllamaEndpoint)+"/api/tags", &resp); err != nil {
		return nil, err
	}
	var out []string
	for _, m := range resp.Models {
		out = append(out, m.Name)
	}
	return out, nil
}

// listOpenAI devuelve los modelos que publica el servidor (GET /models), si lo hace.
func listOpenAI(ctx context.Context, s Settings) ([]string, error) {
	var resp struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	c := Client{Section: s.Section, APIKey: s.APIKey}
	if err := c.GetJSON(ctx, BaseURL(s.Endpoint, OpenAIEndpoint)+"/models", &resp); err != nil {
		return nil, err
	}
	var out []string
	for _, m := range resp.Data {
		out = append(out, m.ID)
	}
	return out, nil
}
