package indexer

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/dduyn/sparck/internal/classify"
	"github.com/dduyn/sparck/internal/config"
)

// watchDebounce es lo que se espera sin nuevos cambios antes de reindexar, para
// agrupar una ráfaga (guardar varios archivos, un git checkout…) en un solo
// indexado.
const watchDebounce = 300 * time.Millisecond

// Settings es una configuración lista para aplicar: la fachada la valida y
// construye el Proveedor; el Engine decide qué hay que cambiar.
type Settings struct {
	Sources    []config.SourceConfig
	Classifier classify.Classifier
	Embeddings config.EmbeddingsConfig
	Embedder   Embedder // nil: sin Proveedor
	Injected   bool     // el Proveedor lo inyecta quien abre la biblioteca, no sale de Embeddings
	// Applied se llama, con el cambio ya confirmado y bajo el bloqueo del
	// indexado, para que el llamador actualice lo suyo.
	Applied func()
}

// Engine es el único dueño de «aplicar una configuración»: el indexado, el
// Proveedor de embeddings y su cola, y los vigilantes de carpetas. Reconfigure
// cambia las tres cosas juntas y decide por sí mismo si el Proveedor cambió.
type Engine struct {
	indexer    *Indexer
	embeddings *Embeddings
	onProvider func(Embedder) // avisa a quien embebe las consultas

	mu         sync.Mutex // protege el resto de estado de aplicación
	sources    []config.SourceConfig
	embCfg     config.EmbeddingsConfig
	injected   bool
	credGen    int // se incrementa al guardar un secreto
	appliedGen int // credGen con el que se construyó el Proveedor vigente

	watchMu    sync.Mutex
	watchers   []*watcher
	watchStops []func() // detienen cada Watch activo y esperan a que termine
}

// NewEngine crea el Engine con la configuración s ya en uso (sin tocar el
// índice). onProvider, si no es nil, recibe el Proveedor vigente cada vez que
// cambia (el inicial lo trae s). Si el Proveedor no arranca devuelve el error.
func NewEngine(ctx context.Context, st interface {
	DocumentStore
	EmbeddingStore
}, s Settings, onProvider func(Embedder)) (*Engine, error) {
	e := &Engine{
		embeddings: NewEmbeddings(st), onProvider: onProvider,
		sources: s.Sources, embCfg: s.Embeddings, injected: s.Injected,
	}
	if err := e.embeddings.Use(ctx, s.Embedder, s.Embeddings.BatchSize); err != nil {
		return nil, err
	}
	// Los Documentos nuevos o modificados tienen Fragmentos sin vector.
	e.indexer = New(st, s.Sources, s.Classifier, e.embeddings.Kick)
	return e, nil
}

// Run sincroniza el índice con el disco (ver Indexer.Run).
func (e *Engine) Run(ctx context.Context) (Report, error) { return e.indexer.Run(ctx) }

// Last devuelve el último indexado terminado (ver Indexer.Last).
func (e *Engine) Last() Run { return e.indexer.Last() }

// Progress devuelve el progreso de la cola vigente (ver Embeddings.Progress).
func (e *Engine) Progress(ctx context.Context) (Progress, bool, error) {
	return e.embeddings.Progress(ctx)
}

// Wait espera a una ronda de embeddings (ver Embeddings.Wait).
func (e *Engine) Wait(ctx context.Context) error { return e.embeddings.Wait(ctx) }

// CredentialSaved anota que se guardó un secreto: el siguiente Reconfigure
// reconstruye el Proveedor aunque su configuración no haya cambiado.
func (e *Engine) CredentialSaved() {
	e.mu.Lock()
	e.credGen++
	e.mu.Unlock()
}

// Reconfigure aplica s sin reiniciar: cambia las Fuentes y las reglas de
// Clasificación y reindexa; el Proveedor se cambia solo si cambió su
// configuración, se inyecta uno o se guardó un secreto desde la última vez; y
// los vigilantes activos pasan a seguir las Fuentes nuevas. Si el indexado
// falla no cambia nada. Si la configuración ya se aplicó pero falló el
// Proveedor o la vigilancia, devuelve el informe y ese error.
func (e *Engine) Reconfigure(ctx context.Context, s Settings) (Report, error) {
	var embedErr error
	rep, err := e.indexer.Reconfigure(ctx, s.Sources, s.Classifier, func() {
		e.mu.Lock()
		changed := s.Injected || e.injected || e.embCfg != s.Embeddings || e.appliedGen != e.credGen
		e.sources, e.embCfg, e.injected, e.appliedGen = s.Sources, s.Embeddings, s.Injected, e.credGen
		e.mu.Unlock()
		if s.Applied != nil {
			s.Applied()
		}
		if changed {
			if e.onProvider != nil {
				e.onProvider(s.Embedder)
			}
			embedErr = e.embeddings.Use(ctx, s.Embedder, s.Embeddings.BatchSize)
		}
	})
	if err != nil {
		return Report{}, err
	}
	if embedErr != nil {
		return rep, fmt.Errorf("embeddings: %w", embedErr)
	}
	if err := e.rewatch(s.Sources); err != nil {
		return rep, fmt.Errorf("watch: %w", err)
	}
	return rep, nil
}

// Close detiene los vigilantes y la cola de embeddings.
func (e *Engine) Close() {
	e.watchMu.Lock()
	stops := e.watchStops
	e.watchStops, e.watchers = nil, nil
	e.watchMu.Unlock()
	for _, stop := range stops {
		stop()
	}
	e.embeddings.Shutdown()
}
