package indexer

import (
	"context"
	"errors"
	"sync"

	"github.com/dduyn/sparck/internal/embedding"
)

// Provider es un Proveedor listo para usar: el Embedder y los ajustes
// resueltos (Adaptador, endpoint, modelo y clave efectiva) con los que se
// construyó. Los ajustes deciden si un Proveedor es el mismo que el vigente.
type Provider struct {
	Embedder  Embedder           // nil: sin Proveedor
	Resolved  embedding.Settings // ajustes resueltos de los que sale Embedder
	BatchSize int
	Injected  bool // lo inyecta quien abre la biblioteca: no sale de Resolved y siempre sustituye al vigente
}

// Embeddings es el único dueño del Proveedor vigente y de su cola: la búsqueda
// y la cola piden el Proveedor aquí, así que cambian juntas. Permite cambiar de
// Proveedor en caliente (Use) sin que quien avisa, espera o consulta el
// progreso tenga que saber que la cola cambió.
type Embeddings struct {
	store EmbeddingStore

	mu     sync.RWMutex
	queue  *EmbedQueue // nil: sin Proveedor
	cur    Provider    // el Proveedor de queue
	set    bool        // ya se aplicó algún Proveedor
	closed bool
}

// NewEmbeddings crea el gestor sin Proveedor; Use pone uno.
func NewEmbeddings(st EmbeddingStore) *Embeddings {
	return &Embeddings{store: st}
}

// same dice si p es el Proveedor vigente: los mismos ajustes resueltos y ninguno
// inyectado.
func (m *Embeddings) same(p Provider) bool {
	return m.set && !p.Injected && !m.cur.Injected && m.cur.Resolved == p.Resolved && m.cur.BatchSize == p.BatchSize
}

// Use pone p como Proveedor y detiene la cola anterior, salvo que sean los
// mismos ajustes resueltos (entonces no hace nada: ni reinicia la cola ni
// descarta vectores). Los vectores de otro modelo se descartan en la primera
// ronda de la cola nueva y, si ya no hay Proveedor, antes de cambiar: si eso
// falla se devuelve el error y sigue el Proveedor anterior. Después de Shutdown
// no hace nada.
func (m *Embeddings) Use(ctx context.Context, p Provider) error {
	m.mu.RLock()
	closed, same, hadQueue := m.closed, m.same(p), m.queue != nil
	m.mu.RUnlock()
	if closed || same {
		return nil
	}
	if p.Embedder == nil && hadQueue {
		if err := m.store.DropOtherModels(ctx, ""); err != nil { // ningún modelo vale ya
			return err
		}
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	var q *EmbedQueue
	if p.Embedder != nil {
		q = NewEmbedQueue(p.Embedder, m.store, p.BatchSize)
	}
	old := m.queue
	m.queue, m.cur, m.set = q, p, true
	m.mu.Unlock()

	if old != nil {
		old.Shutdown()
	}
	if q != nil {
		q.Kick()
		return nil
	}
	if old != nil {
		return m.store.DropOtherModels(ctx, "") // la cola anterior pudo escribir antes de parar
	}
	return nil
}

// Embedder devuelve el Proveedor vigente para embeber consultas; nil si no hay.
func (m *Embeddings) Embedder() Embedder {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.queue == nil {
		return nil
	}
	return m.cur.Embedder
}

// Resolved devuelve los ajustes resueltos del Proveedor vigente y si hay uno.
func (m *Embeddings) Resolved() (embedding.Settings, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cur.Resolved, m.queue != nil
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
