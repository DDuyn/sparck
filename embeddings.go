package library

import (
	"context"
	"fmt"
	"time"

	"github.com/DDuyn-ENC/library/internal/config"
	"github.com/DDuyn-ENC/library/internal/embedding"
)

// Embedder convierte textos en vectores para la búsqueda semántica. La
// configuración elige el Proveedor; WithEmbedder permite inyectar uno propio.
type Embedder = embedding.Embedder

// EmbeddingsConfig configura el Proveedor de embeddings.
type EmbeddingsConfig = config.EmbeddingsConfig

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

// Status es el estado del índice.
type Status struct {
	Documents  int
	Chunks     int
	LastIndex  IndexRun // el último indexado, también los que lanza Watch
	Embeddings EmbeddingsStatus
}

// IndexRun describe el último indexado terminado.
type IndexRun struct {
	At     time.Time   // cuándo terminó; cero si aún no hubo ninguno
	Report IndexReport // vacío si falló
	Error  string      // el error, si falló
}

// EmbeddingsStatus es el estado de la búsqueda semántica.
type EmbeddingsStatus struct {
	Enabled  bool   // hay un Proveedor configurado
	Model    string // modelo del Proveedor
	Embedded int    // Fragmentos con vector
	Pending  int    // Fragmentos a la espera de su vector
	Error    string // último error del Proveedor al calcular vectores, si lo hubo
}

// Status devuelve cuántos Documentos y Fragmentos hay indexados y cómo va el
// cálculo de embeddings.
func (l *Library) Status(ctx context.Context) (Status, error) {
	var st Status
	var err error
	if st.Documents, st.Chunks, err = l.store.Counts(ctx); err != nil {
		return Status{}, err
	}
	last := l.indexer.Last()
	st.LastIndex = IndexRun{At: last.At, Report: last.Report}
	if last.Err != nil {
		st.LastIndex.Error = last.Err.Error()
	}
	if l.queue == nil {
		return st, nil
	}
	p, err := l.queue.Progress(ctx)
	if err != nil {
		return Status{}, err
	}
	st.Embeddings = EmbeddingsStatus{Enabled: true, Model: p.Model, Embedded: p.Embedded, Pending: p.Pending}
	if p.Err != nil {
		st.Embeddings.Error = p.Err.Error()
	}
	return st, nil
}

// WaitEmbeddings calcula los embeddings pendientes y espera a que terminen.
// Devuelve nil enseguida si no hay Proveedor, y el error del Proveedor si falla
// (los pendientes se reintentan en el siguiente Index). Index no espera a los
// embeddings: se calculan en segundo plano; esto es para quien necesite
// esperarlos (la CLI al terminar, los tests).
func (l *Library) WaitEmbeddings(ctx context.Context) error {
	if l.queue == nil {
		return nil
	}
	if err := l.queue.Wait(ctx); err != nil {
		return fmt.Errorf("embeddings: %w", err)
	}
	return nil
}
