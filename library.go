// Package library es la fachada pública: abre un índice, indexa Fuentes de
// Markdown y busca sobre ellas. La CLI y la web solo usan este paquete.
package library

import (
	"context"

	"github.com/DDuyn-ENC/library/internal/config"
	"github.com/DDuyn-ENC/library/internal/model"
	"github.com/DDuyn-ENC/library/internal/source"
	"github.com/DDuyn-ENC/library/internal/store"
)

// Tipos de configuración y resultado, reexportados para los llamadores.
type (
	Config       = config.Config
	ServerConfig = config.ServerConfig
	IndexConfig  = config.IndexConfig
	SourceConfig = config.SourceConfig
	Result       = model.Hit
)

// LoadConfig lee un library.yaml (ver config.Load).
func LoadConfig(path string) (Config, error) { return config.Load(path) }

// IndexReport resume el resultado de indexar.
type IndexReport struct {
	Added int
}

// Library es una biblioteca abierta sobre un índice.
type Library struct {
	cfg   Config
	store *store.Store
}

// Open valida la configuración y abre (o crea) el índice.
func Open(cfg Config) (*Library, error) {
	cfg = cfg.WithDefaults()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	st, err := store.Open(cfg.Index.Path)
	if err != nil {
		return nil, err
	}
	return &Library{cfg: cfg, store: st}, nil
}

// Close libera el índice.
func (l *Library) Close() error { return l.store.Close() }

// Index recorre las Fuentes y guarda sus Documentos en el índice, todo en una
// única transacción: o se indexa todo o nada.
func (l *Library) Index(ctx context.Context) (IndexReport, error) {
	var rep IndexReport
	batch, err := l.store.Begin(ctx)
	if err != nil {
		return rep, err
	}
	defer batch.Rollback()

	for _, src := range l.cfg.Sources {
		err := source.Walk(src, func(d model.Document) error {
			if err := batch.Replace(ctx, d); err != nil {
				return err
			}
			rep.Added++
			return nil
		})
		if err != nil {
			return IndexReport{}, err
		}
	}
	if err := batch.Commit(); err != nil {
		return IndexReport{}, err
	}
	return rep, nil
}

// Search busca texto completo y devuelve los Documentos coincidentes.
func (l *Library) Search(ctx context.Context, query string) ([]Result, error) {
	return l.store.SearchText(ctx, query)
}
