package library

import (
	"context"
	"sync"
	"time"

	"github.com/dduyn/sparck/internal/config"
	"github.com/dduyn/sparck/internal/source"
)

// watchDebounce es lo que se espera sin nuevos cambios antes de reindexar, para
// agrupar una ráfaga (guardar varios archivos, un git checkout…) en un solo
// indexado.
const watchDebounce = 300 * time.Millisecond

// Watch vigila las Fuentes y reindexa de forma incremental cuando cambian
// archivos Markdown (creados, editados, borrados, también en carpetas nuevas).
// Devuelve en cuanto el vigilante está activo y sigue en segundo plano hasta que
// ctx se cancela o se cierra la biblioteca. Si Reconfigure cambia las Fuentes,
// el vigilante sigue a las nuevas y deja las quitadas. Un fallo al reindexar no
// detiene la vigilancia: el siguiente cambio lo reintenta. El resultado de cada
// reindexado (informe, avisos o error) se consulta en Status().LastIndex.
func (l *Library) Watch(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	w := &watcher{ctx: ctx, poke: make(chan struct{}, 1)}
	loop := make(chan struct{})
	// Leer las Fuentes, vigilarlas y registrar el vigilante bajo watchMu: un
	// Reconfigure que cambie las Fuentes entretanto espera en rewatch y lo ve.
	l.watchMu.Lock()
	l.mu.RLock()
	sources := l.cfg.Sources
	l.mu.RUnlock()
	if err := w.follow(sources); err != nil {
		l.watchMu.Unlock()
		cancel()
		return err
	}
	l.watchers = append(l.watchers, w)
	l.watchStops = append(l.watchStops, func() { cancel(); w.unfollow(); <-loop })
	l.watchMu.Unlock()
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
				_, _ = l.Index(ctx) // el resultado queda en Status().LastIndex
			}
		}
	}()
	return nil
}

// rewatch hace que todos los vigilantes activos sigan las Fuentes de sources y
// olvida los que ya terminaron.
func (l *Library) rewatch(sources []config.SourceConfig) error {
	l.watchMu.Lock()
	defer l.watchMu.Unlock()
	var first error
	active := l.watchers[:0]
	for _, w := range l.watchers {
		if w.ctx.Err() != nil {
			continue
		}
		active = append(active, w)
		if err := w.follow(sources); err != nil && first == nil {
			first = err
		}
	}
	clear(l.watchers[len(active):])
	l.watchers = active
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
