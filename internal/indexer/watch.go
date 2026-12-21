package indexer

import (
	"context"
	"sync"
	"time"

	"github.com/dduyn/sparck/internal/config"
	"github.com/dduyn/sparck/internal/source"
)

// Watch vigila las Fuentes y reindexa de forma incremental cuando cambian
// archivos Markdown (creados, editados, borrados, también en carpetas nuevas).
// Devuelve en cuanto el vigilante está activo y sigue en segundo plano hasta que
// ctx se cancela o se cierra la biblioteca. Si Reconfigure cambia las Fuentes,
// el vigilante sigue a las nuevas y deja las quitadas. Un fallo al reindexar no
// detiene la vigilancia: el siguiente cambio lo reintenta. El resultado de cada
// reindexado (informe, avisos o error) se consulta en Last().
func (e *Engine) Watch(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	w := &watcher{ctx: ctx, poke: make(chan struct{}, 1)}
	loop := make(chan struct{})
	// Leer las Fuentes, vigilarlas y registrar el vigilante bajo watchMu: un
	// Reconfigure que cambie las Fuentes entretanto espera en rewatch y lo ve.
	e.watchMu.Lock()
	e.mu.Lock()
	sources := e.sources
	e.mu.Unlock()
	if err := w.follow(sources); err != nil {
		e.watchMu.Unlock()
		cancel()
		return err
	}
	e.watchers = append(e.watchers, w)
	e.watchStops = append(e.watchStops, func() { cancel(); w.unfollow(); <-loop })
	e.watchMu.Unlock()
	go func() {
		defer close(loop)
		timer := time.NewTimer(time.Hour)
		timer.Stop()
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-w.poke:
				timer.Reset(watchDebounce) // cada cambio nuevo aplaza el indexado
			case <-timer.C:
				_, _ = e.Run(ctx) // el resultado queda en Last()
			}
		}
	}()
	return nil
}

// rewatch hace que todos los vigilantes activos sigan las Fuentes de sources y
// olvida los que ya terminaron.
func (e *Engine) rewatch(sources []config.SourceConfig) error {
	e.watchMu.Lock()
	defer e.watchMu.Unlock()
	var first error
	active := e.watchers[:0]
	for _, w := range e.watchers {
		if w.ctx.Err() != nil {
			continue
		}
		active = append(active, w)
		if err := w.follow(sources); err != nil && first == nil {
			first = err
		}
	}
	clear(e.watchers[len(active):])
	e.watchers = active
	return first
}

// watcher es un vigilante de carpetas que se puede apuntar a otras Fuentes sin
// parar su bucle de reindexado.
type watcher struct {
	ctx  context.Context
	poke chan struct{} // avisa al bucle de que algo cambió

	mu   sync.Mutex
	stop context.CancelFunc // detiene el vigilante de carpetas en uso
	done <-chan struct{}
}

// follow empieza a vigilar sources y deja de vigilar las anteriores. Si no
// puede, conserva lo que vigilaba. No hace nada si el vigilante ya terminó.
func (w *watcher) follow(sources []config.SourceConfig) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.ctx.Err() != nil {
		return nil
	}
	ctx, cancel := context.WithCancel(w.ctx)
	done, err := source.Watch(ctx, sources, func() {
		select {
		case w.poke <- struct{}{}:
		default:
		}
	})
	if err != nil {
		cancel()
		return err
	}
	w.release()
	w.stop, w.done = cancel, done
	return nil
}

// unfollow detiene el vigilante de carpetas y espera a que termine.
func (w *watcher) unfollow() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.release()
}

func (w *watcher) release() {
	if w.stop != nil {
		w.stop()
		<-w.done
		w.stop, w.done = nil, nil
	}
}
