// Package embedding define el Proveedor de embeddings (la interfaz Embedder) y
// construye el que indica la configuración. Es la única costura interna de la
// biblioteca: los tests inyectan un Embedder falso y determinista.
package embedding

import (
	"context"
	"errors"
	"fmt"
)

// Embedder convierte textos en vectores. Los vectores de un mismo modelo son
// comparables entre sí; los de modelos distintos, no.
type Embedder interface {
	// Model identifica el modelo. Si cambia, los vectores ya guardados dejan de
	// valer y se recalculan.
	Model() string

	// Embed devuelve un vector por texto, en el mismo orden. Se llama con lotes
	// de textos (los Fragmentos pendientes) y con la consulta de una búsqueda.
	Embed(ctx context.Context, texts []string) ([][]float32, error)
}

// Settings es lo que hace falta de la configuración para elegir un Proveedor.
type Settings struct {
	Provider string // "none" (o vacío) desactiva la búsqueda semántica
	Endpoint string // URL base; vacío = la de por defecto del adaptador
	Model    string
	APIKey   string // valor ya leído de la variable de entorno
	KeyEnv   string // nombre de esa variable (solo para los mensajes de error)
}

// New devuelve el Proveedor que indican los ajustes, o nil si la semántica está
// desactivada ("none"). Falla si el Proveedor no existe.
func New(s Settings) (Embedder, error) {
	switch s.Provider {
	case "", "none":
		return nil, nil
	}
	if s.Provider != "ollama" && s.Provider != "openai" {
		return nil, fmt.Errorf("embeddings: unknown provider %q", s.Provider)
	}
	if s.Model == "" {
		return nil, errors.New("embeddings: model is required")
	}
	if s.KeyEnv != "" && s.APIKey == "" {
		return nil, fmt.Errorf("embeddings: environment variable %s (api_key_env) is empty or unset", s.KeyEnv)
	}
	switch s.Provider {
	case "ollama":
		return newOllama(s), nil
	case "openai":
		if s.Endpoint == "" && s.APIKey == "" {
			return nil, errors.New("embeddings: provider openai needs api_key_env (or an endpoint of a compatible server)")
		}
		return newOpenAI(s), nil
	}
	return nil, fmt.Errorf("embeddings: unknown provider %q", s.Provider)
}
