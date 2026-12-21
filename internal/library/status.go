package library

import (
	"context"
	"fmt"
	"time"

	"github.com/dduyn/sparck/internal/embedding"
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
	Cause    Cause  // causa clasificada del último fallo del Proveedor; vacía si no falló. Nunca su texto (puede traer una clave)
	Provider string // identificador del Proveedor del catálogo (Provider.ID)
}

// Status devuelve cuántos Documentos y Fragmentos hay indexados y cómo va el
// cálculo de embeddings.
func (l *Library) Status(ctx context.Context) (Status, error) {
	var st Status
	var err error
	if st.Documents, st.Chunks, err = l.store.Counts(ctx); err != nil {
		return Status{}, err
	}
	last := l.engine.Last()
	st.LastIndex = IndexRun{At: last.At, Report: last.Report}
	if last.Err != nil {
		st.LastIndex.Error = last.Err.Error()
	}
	resolved, _ := l.engine.Resolved()
	p, enabled, err := l.engine.Progress(ctx)
	if err != nil {
		return Status{}, err
	}
	if !enabled {
		return st, nil
	}
	st.Embeddings = EmbeddingsStatus{Enabled: true, Model: p.Model, Embedded: p.Embedded, Pending: p.Pending,
		Provider: providerID(resolved)}
	if p.Err != nil {
		st.Embeddings.Cause = ClassifyError(p.Err)
	}
	return st, nil
}

// WaitEmbeddings calcula los embeddings pendientes y espera a que terminen.
// Devuelve nil enseguida si no hay Proveedor, y el error del Proveedor si falla
// (los pendientes se reintentan en el siguiente Index). Index no espera a los
// embeddings: se calculan en segundo plano; esto es para quien necesite
// esperarlos (la CLI al terminar, los tests).
func (l *Library) WaitEmbeddings(ctx context.Context) error {
	if err := l.engine.Wait(ctx); err != nil {
		return fmt.Errorf("embeddings: %w", err)
	}
	return nil
}

// providerID es el identificador del catálogo del Proveedor vigente, deducido de
// sus ajustes resueltos y no de la configuración, que puede ir por delante.
func providerID(s embedding.Settings) string {
	p, _ := embedding.ProviderOf(s.Adapter, s.Endpoint)
	return p.ID
}
