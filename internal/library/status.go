package library

import (
	"context"
	"errors"
	"fmt"
	"time"
)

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
	Error    string // último error del Proveedor, clasificado y en castellano; nunca su texto (puede traer una clave)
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
	p, enabled, err := l.embeddings.Progress(ctx)
	if err != nil {
		return Status{}, err
	}
	if !enabled {
		return st, nil
	}
	st.Embeddings = EmbeddingsStatus{Enabled: true, Model: p.Model, Embedded: p.Embedded, Pending: p.Pending}
	if p.Err != nil {
		st.Embeddings.Error = describeProviderError(p.Err)
	}
	return st, nil
}

// WaitEmbeddings calcula los embeddings pendientes y espera a que terminen.
// Devuelve nil enseguida si no hay Proveedor, y el error del Proveedor si falla
// (los pendientes se reintentan en el siguiente Index). Index no espera a los
// embeddings: se calculan en segundo plano; esto es para quien necesite
// esperarlos (la CLI al terminar, los tests).
func (l *Library) WaitEmbeddings(ctx context.Context) error {
	if err := l.embeddings.Wait(ctx); err != nil {
		return fmt.Errorf("embeddings: %w", err)
	}
	return nil
}

// describeProviderError clasifica el error del Proveedor en un mensaje en
// castellano. Nunca incluye el texto del error: puede traer el cuerpo de la
// respuesta, que algunos Proveedores rellenan con la petición (y su clave).
// El texto completo se registra al fallar la ronda (indexer.EmbedQueue).
func describeProviderError(err error) string {
	switch {
	case errors.Is(err, ErrUnreachable):
		return "sin conexión con el Proveedor"
	case errors.Is(err, ErrUnauthorized):
		return "el Proveedor rechaza la clave"
	case errors.Is(err, ErrModelNotFound):
		return "el Proveedor no conoce el modelo"
	}
	return "el Proveedor ha respondido con un error (detalle en el registro de Sparck)"
}
