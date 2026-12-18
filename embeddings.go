package library

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/DDuyn-ENC/library/internal/config"
	"github.com/DDuyn-ENC/library/internal/embed"
	"github.com/DDuyn-ENC/library/internal/model"
	"github.com/DDuyn-ENC/library/internal/search"
	"github.com/DDuyn-ENC/library/internal/store"
)

// Embedder convierte textos en vectores para la búsqueda semántica. La
// configuración elige el Proveedor; WithEmbedder permite inyectar uno propio.
type Embedder = embed.Embedder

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
	Embeddings EmbeddingsStatus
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
	if l.embeds == nil {
		return st, nil
	}
	name := l.embeds.embedder.Model()
	st.Embeddings = EmbeddingsStatus{Enabled: true, Model: name}
	if st.Embeddings.Embedded, err = l.store.CountEmbedded(ctx, name); err != nil {
		return Status{}, err
	}
	if st.Embeddings.Pending, err = l.store.CountPending(ctx, name); err != nil {
		return Status{}, err
	}
	if e := l.embeds.lastError(); e != nil {
		st.Embeddings.Error = e.Error()
	}
	return st, nil
}

// WaitEmbeddings espera a que no queden Fragmentos sin embedding. Devuelve nil
// enseguida si no hay Proveedor, y el error del Proveedor si falla (los
// pendientes se reintentan en el siguiente Index). Index no espera a los
// embeddings: se calculan en segundo plano; esto es para quien necesite
// esperarlos (la CLI al terminar, los tests).
func (l *Library) WaitEmbeddings(ctx context.Context) error {
	q := l.embeds
	if q == nil {
		return nil
	}
	q.kick()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		pending, err := l.store.CountPending(ctx, q.embedder.Model())
		if err != nil {
			return err
		}
		if pending == 0 {
			return nil
		}
		if err := q.lastError(); err != nil {
			return fmt.Errorf("embeddings: %w", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
}

// searchCandidates es el nº de Fragmentos que aporta cada lista (texto y
// semántica) a la fusión.
const searchCandidates = 50

// queryEmbedTimeout acota lo que puede tardar el Proveedor en embeber una
// consulta: pasado ese tiempo la búsqueda sigue solo con texto.
const queryEmbedTimeout = 3 * time.Second

// semanticHits devuelve los Fragmentos más parecidos a la consulta según el
// Proveedor, o nil si no se puede (sin vectores, Proveedor caído o lento): la
// búsqueda semántica es un añadido, nunca una causa de error.
func (l *Library) semanticHits(ctx context.Context, query string, f model.Filters) []model.ChunkHit {
	e := l.embeds.embedder
	// Primero los vectores: sin ninguno con el que comparar no hay que molestar
	// al Proveedor (y un Proveedor colgado no retrasa las búsquedas mientras
	// todavía no hay nada calculado).
	candidates, err := l.store.Vectors(ctx, e.Model(), f)
	if err != nil || len(candidates) == 0 {
		return nil
	}
	qctx, cancel := context.WithTimeout(ctx, queryEmbedTimeout)
	defer cancel()
	vecs, err := e.Embed(qctx, []string{query})
	if err != nil || len(vecs) != 1 {
		return nil
	}
	nearest := search.Nearest(vecs[0], candidates, searchCandidates)
	if len(nearest) == 0 {
		return nil
	}
	ids := make([]int64, len(nearest))
	for i, n := range nearest {
		ids[i] = n.ChunkID
	}
	byID, err := l.store.ChunkHits(ctx, ids)
	if err != nil {
		return nil
	}
	out := make([]model.ChunkHit, 0, len(nearest))
	for _, n := range nearest {
		if h, ok := byID[n.ChunkID]; ok {
			h.Hit.Score = n.Score
			out = append(out, h)
		}
	}
	return out
}

// embedQueue calcula en segundo plano los embeddings de los Fragmentos que no
// los tienen. La cola es el propio índice (los Fragmentos sin vector del modelo
// actual), así que sobrevive a reinicios y no hay nada que sincronizar: un
// aviso (kick) despierta al trabajador, que vacía los pendientes por lotes.
type embedQueue struct {
	embedder  Embedder
	store     *store.Store
	batchSize int

	wake   chan struct{}
	cancel context.CancelFunc
	done   chan struct{}
	stop   sync.Once

	mu  sync.Mutex
	err error // error de la última ronda
}

func newEmbedQueue(e Embedder, st *store.Store, batchSize int) *embedQueue {
	ctx, cancel := context.WithCancel(context.Background())
	q := &embedQueue{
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

// kick pide una ronda de embeddings y olvida el error de la anterior.
func (q *embedQueue) kick() {
	q.setError(nil)
	select {
	case q.wake <- struct{}{}:
	default: // ya hay una ronda pedida
	}
}

func (q *embedQueue) run(ctx context.Context) {
	defer close(q.done)
	for {
		select {
		case <-ctx.Done():
			return
		case <-q.wake:
		}
		if err := q.drain(ctx); err != nil && ctx.Err() == nil {
			q.setError(err)
		}
	}
}

// drain embebe los Fragmentos pendientes, por lotes, hasta que no queden o algo
// falle. Antes descarta los vectores de otros modelos.
func (q *embedQueue) drain(ctx context.Context) error {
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
			texts[i] = embed.Text(c.Title, c.Breadcrumb, c.Content)
		}
		vecs, err := q.embedder.Embed(ctx, texts)
		if err != nil {
			return err
		}
		if len(vecs) != len(batch) {
			return fmt.Errorf("el Proveedor devolvió %d vectores para %d textos", len(vecs), len(batch))
		}
		items := make([]model.ChunkVector, len(batch))
		for i, c := range batch {
			if len(vecs[i]) == 0 {
				return errors.New("el Proveedor devolvió un vector vacío")
			}
			items[i] = model.ChunkVector{ChunkID: c.ID, Vector: vecs[i]}
		}
		if err := q.store.SaveEmbeddings(ctx, name, items); err != nil {
			return err
		}
	}
}

func (q *embedQueue) setError(err error) {
	q.mu.Lock()
	q.err = err
	q.mu.Unlock()
}

func (q *embedQueue) lastError() error {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.err
}

// shutdown cancela el trabajo en curso y espera a que el trabajador termine.
func (q *embedQueue) shutdown() {
	q.stop.Do(func() {
		q.cancel()
		<-q.done
	})
}
