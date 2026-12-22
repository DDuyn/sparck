package library

import (
	"os"
	"time"

	"github.com/dduyn/sparck/internal/embedding"
)

// Embedder convierte textos en vectores para la búsqueda semántica. La
// configuración elige el Proveedor; WithEmbedder permite inyectar uno propio.
type Embedder = embedding.Embedder

// Option ajusta cómo se abre la biblioteca.
type Option func(*options)

type options struct {
	embedder  Embedder
	credsPath string
	getenv    func(string) string
	silence   time.Duration
}

// WithCredentialsFile indica dónde se guardan los secretos (credentials.json).
// Sin ella se usa la carpeta de usuario de Sparck.
func WithCredentialsFile(path string) Option {
	return func(o *options) { o.credsPath = path }
}

// WithEnv sustituye la lectura de variables de entorno (api_key_env), pensada
// para comprobar cuántas veces se resuelve una clave. Sin ella se usa os.Getenv.
func WithEnv(getenv func(string) string) Option {
	return func(o *options) { o.getenv = getenv }
}

// WithEmbedder usa e como Proveedor de embeddings en lugar del que indique la
// configuración.
func WithEmbedder(e Embedder) Option {
	return func(o *options) { o.embedder = e }
}

// WithAnswerSilence fija cuánto puede callar el Proveedor del Bibliotecario,
// antes de empezar o a media Respuesta, sin que se dé por caído. Sin ella, dos
// minutos.
func WithAnswerSilence(d time.Duration) Option {
	return func(o *options) { o.silence = d }
}

// env devuelve la lectura de variables de entorno de las opciones.
func (o options) env() func(string) string {
	if o.getenv != nil {
		return o.getenv
	}
	return os.Getenv
}

// collect aplica las opciones sobre unas options vacías.
func collect(opts []Option) options {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	return o
}
