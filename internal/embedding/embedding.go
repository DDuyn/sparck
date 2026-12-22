// Package embedding define el Embedder y construye el que indica la
// configuración: los adaptadores que calculan vectores. Lo común de los
// Proveedores está en el paquete provider. Embedder es la única costura interna
// de la biblioteca: los tests inyectan uno falso y determinista.
package embedding

import (
	"context"
	"errors"

	"github.com/dduyn/sparck/internal/provider"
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

// New devuelve el Proveedor que indican los ajustes, o nil si la semántica está
// desactivada ("none"). Falla con los errores de Validate.
func New(s provider.Settings) (Embedder, error) {
	p, err := provider.Resolve(s)
	if err != nil {
		return nil, err
	}
	if err := provider.Validate(p, s); err != nil {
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
// de provider cuando se reconocen.
func Check(ctx context.Context, s provider.Settings) error {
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
