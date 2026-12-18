package library

import "github.com/dduyn/sparck/internal/embedding"

// Embedder convierte textos en vectores para la búsqueda semántica. La
// configuración elige el Proveedor; WithEmbedder permite inyectar uno propio.
type Embedder = embedding.Embedder

// Option ajusta cómo se abre la biblioteca.
type Option func(*options)

type options struct {
	embedder Embedder
}

// WithEmbedder usa e como Proveedor de embeddings en lugar del que indique la
// configuración.
func WithEmbedder(e Embedder) Option {
	return func(o *options) { o.embedder = e }
}

// collect aplica las opciones sobre unas options vacías.
func collect(opts []Option) options {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	return o
}
