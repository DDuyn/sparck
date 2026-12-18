package library

import (
	"context"
	"time"

	"github.com/DDuyn-ENC/library/internal/source"
)

// watchDebounce es lo que se espera sin nuevos cambios antes de reindexar, para
// agrupar una ráfaga (guardar varios archivos, un git checkout…) en un solo
// indexado.
const watchDebounce = 300 * time.Millisecond

// Watch vigila las Fuentes y reindexa de forma incremental cuando cambian
// archivos Markdown (creados, editados, borrados, también en carpetas nuevas).
// Devuelve en cuanto el vigilante está activo y sigue en segundo plano hasta que
// ctx se cancela o se cierra la biblioteca. Un fallo al reindexar no detiene la
// vigilancia: el siguiente cambio lo reintenta. El resultado de cada reindexado
// (informe, avisos o error) se consulta en Status().LastIndex.
func (l *Library) Watch(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	poke := make(chan struct{}, 1)
	done, err := source.Watch(ctx, l.cfg.Sources, func() {
		select {
		case poke <- struct{}{}:
		default:
		}
	})
	if err != nil {
		cancel()
		return err
	}
	loop := make(chan struct{})
	l.watchMu.Lock()
	l.watchStops = append(l.watchStops, func() { cancel(); <-done; <-loop })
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
			case <-poke:
				timer.Reset(watchDebounce) // cada cambio nuevo aplaza el indexado
			case <-timer.C:
				_, _ = l.Index(ctx) // el resultado queda en Status().LastIndex
			}
		}
	}()
	return nil
}
