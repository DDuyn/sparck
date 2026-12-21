package indexer

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"

	"github.com/dduyn/sparck/internal/mdparse"
	"github.com/dduyn/sparck/internal/model"
)

// Embedder convierte textos en vectores: es lo que la cola necesita del
// Proveedor de embeddings.
type Embedder interface {
	Model() string
	Embed(ctx context.Context, texts []string) ([][]float32, error)
}

// EmbeddingStore es lo que la cola de embeddings necesita del índice.
type EmbeddingStore interface {
	DropOtherModels(ctx context.Context, model string) error
	PendingChunks(ctx context.Context, model string, limit int) ([]model.PendingChunk, error)
	SaveEmbeddings(ctx context.Context, model string, items []model.ChunkEmbedding) error
	CountEmbedded(ctx context.Context, model string) (int, error)
	CountPending(ctx context.Context, model string) (int, error)
}

// ErrQueueClosed lo devuelve Wait si la cola se detiene mientras se espera.
var ErrQueueClosed = errors.New("embedding queue closed")

// EmbedQueue calcula en segundo plano los embeddings de los Fragmentos que no
// los tienen. La cola es el propio índice (los Fragmentos sin vector del modelo
// actual), así que sobrevive a reinicios y no hay nada que sincronizar: un aviso
// (Kick) despierta al trabajador, que vacía los pendientes por lotes en una
// ronda.
type EmbedQueue struct {
	embedder  Embedder
	store     EmbeddingStore
	batchSize int

	wake   chan struct{}
	cancel context.CancelFunc
	done   chan struct{}
	stop   sync.Once

	mu        sync.Mutex
	started   uint64        // nº de rondas empezadas
	finished  uint64        // nº de la última ronda terminada
	err       error         // resultado de la última ronda terminada
	roundDone chan struct{} // se cierra (y se renueva) al terminar cada ronda
}

// Progress es el estado de los embeddings del modelo actual.
type Progress struct {
	Model    string
	Embedded int   // Fragmentos con vector
	Pending  int   // Fragmentos a la espera de su vector
	Err      error // error de la última ronda, o nil
}

// NewEmbedQueue arranca el trabajador. Hay que detenerlo con Shutdown.
func NewEmbedQueue(e Embedder, st EmbeddingStore, batchSize int) *EmbedQueue {
	ctx, cancel := context.WithCancel(context.Background())
	q := &EmbedQueue{
		embedder:  e,
		store:     st,
		batchSize: batchSize,
		wake:      make(chan struct{}, 1),
		cancel:    cancel,
		done:      make(chan struct{}),
		roundDone: make(chan struct{}),
	}
	go q.run(ctx)
	return q
}

// Kick pide una ronda. Varias peticiones seguidas se agrupan en una.
func (q *EmbedQueue) Kick() {
	select {
	case q.wake <- struct{}{}:
	default: // ya hay una ronda pedida
	}
}

// Wait pide una ronda y espera a que termine. Devuelve su error: nil si quedaron
// embebidos todos los pendientes, o el del Proveedor si falló (lo pendiente se
// reintenta en la siguiente ronda).
func (q *EmbedQueue) Wait(ctx context.Context) error {
	q.mu.Lock()
	want := q.started + 1 // la primera ronda que empiece a partir de ahora
	q.mu.Unlock()
	q.Kick()
	for {
		q.mu.Lock()
		if q.finished >= want {
			err := q.err
			q.mu.Unlock()
			return err
		}
		next := q.roundDone
		q.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-q.done:
			return ErrQueueClosed
		case <-next:
		}
	}
}

// Progress cuenta los Fragmentos embebidos y pendientes del modelo actual y
// adjunta el error de la última ronda.
func (q *EmbedQueue) Progress(ctx context.Context) (Progress, error) {
	p := Progress{Model: q.embedder.Model()}
	var err error
	if p.Embedded, err = q.store.CountEmbedded(ctx, p.Model); err != nil {
		return Progress{}, err
	}
	if p.Pending, err = q.store.CountPending(ctx, p.Model); err != nil {
		return Progress{}, err
	}
	q.mu.Lock()
	p.Err = q.err
	q.mu.Unlock()
	return p, nil
}

// Shutdown cancela el trabajo en curso y espera a que el trabajador termine.
// Se puede llamar más de una vez.
func (q *EmbedQueue) Shutdown() {
	q.stop.Do(func() {
		q.cancel()
		<-q.done
	})
}

func (q *EmbedQueue) run(ctx context.Context) {
	defer close(q.done)
	for {
		select {
		case <-ctx.Done():
			return
		case <-q.wake:
		}
		q.mu.Lock()
		q.started++
		round := q.started
		q.mu.Unlock()

		err := q.safeDrain(ctx)
		if ctx.Err() != nil {
			return // detenida: una ronda cortada no es un fallo del Proveedor
		}
		if err != nil {
			log.Printf("indexer: embeddings round failed: %v", err) // el estado solo enseña un mensaje clasificado
		}
		q.mu.Lock()
		q.finished, q.err = round, err // nil si salió bien: un error viejo no se queda para siempre
		close(q.roundDone)
		q.roundDone = make(chan struct{})
		q.mu.Unlock()
	}
}

// safeDrain vacía los pendientes sin dejar que un Proveedor que entra en pánico
// tumbe el proceso: lo convierte en un error de la ronda.
func (q *EmbedQueue) safeDrain(ctx context.Context) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("embedding provider panicked: %v", r)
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
			texts[i] = embedText(c.Title, c.Breadcrumb, c.Content)
		}
		vecs, err := q.embedder.Embed(ctx, texts)
		if err != nil {
			return err
		}
		if len(vecs) != len(batch) {
			return fmt.Errorf("embedding provider returned %d vectors for %d texts", len(vecs), len(batch))
		}
		items := make([]model.ChunkEmbedding, len(batch))
		for i, c := range batch {
			if len(vecs[i]) == 0 {
				return errors.New("embedding provider returned an empty vector")
			}
			items[i] = model.ChunkEmbedding{Chunk: c, Vector: vecs[i]}
		}
		if err := q.store.SaveEmbeddings(ctx, name, items); err != nil {
			return err
		}
	}
}

// embedText construye el texto que se embebe de un Fragmento: "título › ruta de
// encabezados", una línea en blanco y el contenido. Si la ruta ya empieza por el
// título (lo habitual: el título es el H1), no se repite; si no hay ruta, va
// solo el título.
func embedText(title, breadcrumb, content string) string {
	head := breadcrumb
	switch {
	case head == "":
		head = title
	case title != "" && head != title && !strings.HasPrefix(head, title+mdparse.BreadcrumbSep):
		head = title + mdparse.BreadcrumbSep + head
	}
	if content == "" {
		return head
	}
	return head + "\n\n" + content
}
