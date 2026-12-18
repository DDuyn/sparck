// Package indexer orquesta el trabajo en segundo plano del índice. Hoy es la cola
// que calcula los embeddings de los Fragmentos que no los tienen.
package indexer

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/DDuyn-ENC/library/internal/embedding"
	"github.com/DDuyn-ENC/library/internal/model"
)

// Store es lo que la cola necesita del índice.
type Store interface {
	DropOtherModels(ctx context.Context, model string) error
	PendingChunks(ctx context.Context, model string, limit int) ([]model.PendingChunk, error)
	SaveEmbeddings(ctx context.Context, model string, items []model.ChunkEmbedding) error
}

// EmbedQueue calcula en segundo plano los embeddings de los Fragmentos que no
// los tienen. La cola es el propio índice (los Fragmentos sin vector del modelo
// actual), así que sobrevive a reinicios y no hay nada que sincronizar: un aviso
// (Kick) despierta al trabajador, que vacía los pendientes por lotes.
type EmbedQueue struct {
	embedder  embedding.Embedder
	store     Store
	batchSize int

	wake   chan struct{}
	cancel context.CancelFunc
	done   chan struct{}
	stop   sync.Once

	mu  sync.Mutex
	err error // resultado de la última ronda
}

// NewEmbedQueue arranca el trabajador. Hay que detenerlo con Shutdown.
func NewEmbedQueue(e embedding.Embedder, st Store, batchSize int) *EmbedQueue {
	ctx, cancel := context.WithCancel(context.Background())
	q := &EmbedQueue{
		embedder:  e,
		store:     st,
		batchSize: batchSize,
		wake:      make(chan struct{}, 1),
		cancel:    cancel,
		done:      make(chan struct{}),
	}
	go q.run(ctx)
	return q
}

// Kick pide una ronda de embeddings y olvida el error de la anterior.
func (q *EmbedQueue) Kick() {
	q.setError(nil)
	select {
	case q.wake <- struct{}{}:
	default: // ya hay una ronda pedida
	}
}

// Err devuelve el error de la última ronda, o nil si salió bien o aún no hubo.
func (q *EmbedQueue) Err() error {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.err
}

// Shutdown cancela el trabajo en curso y espera a que el trabajador termine.
// Se puede llamar más de una vez.
func (q *EmbedQueue) Shutdown() {
	q.stop.Do(func() {
		q.cancel()
		<-q.done
	})
}

func (q *EmbedQueue) setError(err error) {
	q.mu.Lock()
	q.err = err
	q.mu.Unlock()
}

func (q *EmbedQueue) run(ctx context.Context) {
	defer close(q.done)
	for {
		select {
		case <-ctx.Done():
			return
		case <-q.wake:
		}
		err := q.safeDrain(ctx)
		if ctx.Err() == nil {
			q.setError(err) // nil si salió bien: un error viejo no se queda para siempre
		}
	}
}

// safeDrain vacía los pendientes sin dejar que un Proveedor que entra en pánico
// tumbe el proceso: lo convierte en un error de la ronda.
func (q *EmbedQueue) safeDrain(ctx context.Context) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("el Proveedor de embeddings entró en pánico: %v", r)
		}
	}()
	return q.drain(ctx)
}

// drain embebe los Fragmentos pendientes, por lotes, hasta que no queden o algo
// falle. Antes descarta los vectores de otros modelos.
func (q *EmbedQueue) drain(ctx context.Context) error {
	name := q.embedder.Model()
	if err := q.store.DropOtherModels(ctx, name); err != nil {
		return err
	}
	for {
		batch, err := q.store.PendingChunks(ctx, name, q.batchSize)
		if err != nil {
			return err
		}
		if len(batch) == 0 {
			return nil
		}
		texts := make([]string, len(batch))
		for i, c := range batch {
			texts[i] = embedding.Text(c.Title, c.Breadcrumb, c.Content)
		}
		vecs, err := q.embedder.Embed(ctx, texts)
		if err != nil {
			return err
		}
		if len(vecs) != len(batch) {
			return fmt.Errorf("el Proveedor devolvió %d vectores para %d textos", len(vecs), len(batch))
		}
		items := make([]model.ChunkEmbedding, len(batch))
		for i, c := range batch {
			if len(vecs[i]) == 0 {
				return errors.New("el Proveedor devolvió un vector vacío")
			}
			items[i] = model.ChunkEmbedding{Chunk: c, Vector: vecs[i]}
		}
		if err := q.store.SaveEmbeddings(ctx, name, items); err != nil {
			return err
		}
	}
}
