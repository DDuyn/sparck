// Package embedding define el Proveedor de embeddings (la interfaz Embedder) y
// construye el que indica la configuración. Es la única costura interna de la
// biblioteca: los tests inyectan un Embedder falso y determinista.
package embedding

import (
	"context"
	"errors"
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
	Adapter  string // "none" (o vacío) desactiva la búsqueda semántica
	Endpoint string // URL base; vacío = la de por defecto del Adaptador
	Model    string
	APIKey   string // clave ya resuelta (ver library: variable, tecleada o credentials.json)
	KeyEnv   string // nombre de api_key_env (solo para los mensajes de error)
}

// Resolve deduce el Proveedor de s. Un Adaptador desconocido devuelve un
// *FieldError sobre el campo provider.
func Resolve(s Settings) (Provider, error) {
	p, ok := ProviderOf(s.Adapter, s.Endpoint)
	if !ok {
		return Provider{}, UnknownProvider(s.Adapter)
	}
	return p, nil
}

// New devuelve el Proveedor que indican los ajustes, o nil si la semántica está
// desactivada ("none"). Falla con los errores de Validate.
func New(s Settings) (Embedder, error) {
	p, err := Resolve(s)
	if err != nil {
		return nil, err
	}
	if err := Validate(p, s); err != nil {
		return nil, err
	}
	switch p.Adapter {
	case "ollama":
		return newOllama(s), nil
	case "openai":
		return newOpenAI(s), nil
	}
	return nil, nil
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
	var l modelLister
	switch s.Adapter {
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
