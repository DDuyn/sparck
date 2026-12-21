// Package embedding define el Proveedor de embeddings (la interfaz Embedder) y
// construye el que indica la configuración. Es la única costura interna de la
// biblioteca: los tests inyectan un Embedder falso y determinista.
package embedding

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sort"
)

// Causas con las que falla una prueba de conexión o un listado de modelos; se
// reconocen con errors.Is.
var (
	ErrUnreachable   = errors.New("embeddings: provider is unreachable")
	ErrUnauthorized  = errors.New("embeddings: the provider rejected the API key")
	ErrModelNotFound = errors.New("embeddings: the provider does not know the model")
	ErrNoModelList   = errors.New("embeddings: the provider does not list its models")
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

// Check comprueba que el Proveedor responde: embebe un texto corto. Los fallos
// llevan una de las causas ErrUnreachable, ErrUnauthorized o ErrModelNotFound
// cuando se reconocen.
func Check(ctx context.Context, s Settings) error {
	e, err := New(s)
	if err != nil {
		return err
	}
	if e == nil {
		return errors.New("embeddings: no provider selected")
	}
	_, err = e.Embed(ctx, []string{"Sparck"})
	return err
}

// modelLister lo implementan los adaptadores que saben listar sus modelos.
type modelLister interface {
	Models(ctx context.Context) ([]string, error)
}

// GitHubModelsEndpoint es el endpoint de inferencia de GitHub Models, compatible
// con OpenAI. No publica /models (el catálogo está en otra ruta).
const GitHubModelsEndpoint = "https://models.github.ai/inference"

// IsGitHubModels indica si endpoint es de GitHub Models.
func IsGitHubModels(endpoint string) bool {
	u, err := url.Parse(endpoint)
	g, _ := url.Parse(GitHubModelsEndpoint)
	return err == nil && u.Hostname() == g.Hostname()
}

// Flavor deduce la variante de Proveedor de una configuración: "none",
// "ollama", "openai" (el oficial o sin endpoint), "github" u "other" (un
// servidor compatible con OpenAI).
func Flavor(provider, endpoint string) string {
	switch provider {
	case "", "none":
		return "none"
	case "ollama":
		return "ollama"
	}
	u, err := url.Parse(endpoint)
	o, _ := url.Parse(OpenAIEndpoint)
	switch {
	case endpoint == "" || (err == nil && u.Hostname() == o.Hostname()):
		return "openai"
	case err == nil && IsGitHubModels(endpoint):
		return "github"
	}
	return "other"
}

// CanListModels indica si el Proveedor de s ofrece listar sus modelos; si no,
// la interfaz oculta el control.
func CanListModels(s Settings) bool {
	switch s.Provider {
	case "ollama":
		return true
	case "openai":
		return !IsGitHubModels(s.Endpoint)
	}
	return false
}

// Models lista los modelos del Proveedor, ordenados. Devuelve ErrNoModelList si
// el Proveedor no lo ofrece.
func Models(ctx context.Context, s Settings) ([]string, error) {
	if !CanListModels(s) {
		return nil, ErrNoModelList
	}
	var l modelLister
	switch s.Provider {
	case "ollama":
		l = newOllama(s)
	case "openai":
		l = newOpenAI(s)
	}
	models, err := l.Models(ctx)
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
