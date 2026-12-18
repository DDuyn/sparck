package indexer

import (
	"context"
	"errors"
	"sync"
)

// Embeddings es el Proveedor de embeddings vigente y su cola. Permite cambiar
// de Proveedor en caliente (Use) sin que quien avisa, espera o consulta el
// progreso tenga que saber que la cola cambió.
type Embeddings struct {
	store EmbeddingStore

	mu     sync.RWMutex
	queue  *EmbedQueue // nil: sin Proveedor
	closed bool
}

// NewEmbeddings crea el gestor sin Proveedor; Use pone uno.
func NewEmbeddings(st EmbeddingStore) *Embeddings {
	return &Embeddings{store: st}
}

// Use pone e como Proveedor (nil: ninguno) y detiene la cola anterior. Los
// vectores de otro modelo se descartan en la primera ronda de la cola nueva y,
// si ya no hay Proveedor, enseguida. Después de Shutdown no hace nada.
func (m *Embeddings) Use(ctx context.Context, e Embedder, batchSize int) error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	var q *EmbedQueue
	if e != nil {
		q = NewEmbedQueue(e, m.store, batchSize)
	}
	old := m.queue
	m.queue = q
	m.mu.Unlock()

	if old != nil {
		old.Shutdown()
	}
	if q != nil {
		q.Kick()
		return nil
	}
	if old != nil {
		return m.store.DropOtherModels(ctx, "") // ningún modelo vale ya
	}
	return nil
}

func (m *Embeddings) current() *EmbedQueue {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.queue
}

// Kick pide una ronda a la cola vigente, si hay Proveedor.
func (m *Embeddings) Kick() {
	if q := m.current(); q != nil {
		q.Kick()
	}
}

// Wait pide una ronda y espera a que termine (ver EmbedQueue.Wait). Sin
// Proveedor devuelve nil enseguida. Si Use cambia de cola mientras espera,
// espera a una ronda de la cola nueva.
func (m *Embeddings) Wait(ctx context.Context) error {
	q := m.current()
	for q != nil {
		err := q.Wait(ctx)
		next := m.current()
		if !errors.Is(err, ErrQueueClosed) || next == q {
			return err
		}
		q = next
	}
	return nil
}

// Progress devuelve el progreso de la cola vigente; enabled es false si no hay
// Proveedor.
func (m *Embeddings) Progress(ctx context.Context) (p Progress, enabled bool, err error) {
	q := m.current()
	if q == nil {
		return Progress{}, false, nil
	}
	p, err = q.Progress(ctx)
	return p, true, err
}

// Shutdown detiene la cola vigente. Se puede llamar más de una vez.
func (m *Embeddings) Shutdown() {
	m.mu.Lock()
	q := m.queue
	m.queue, m.closed = nil, true
	m.mu.Unlock()
	if q != nil {
		q.Shutdown()
	}
}
