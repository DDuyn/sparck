// Package library es la fachada pública: abre un índice, indexa Fuentes de
// Markdown y busca sobre ellas. La CLI y la web solo usan este paquete.
package library

import (
	"context"
	"fmt"
	"strings"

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
	Added     int      // documentos nuevos
	Modified  int      // documentos cuyo contenido cambió
	Deleted   int      // documentos que ya no existen en disco
	Unchanged int      // documentos idénticos, no reprocesados
	Warnings  []string // archivos que no se pudieron indexar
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

// Index sincroniza el índice con el disco, en una única transacción: solo se
// reescriben los Documentos nuevos o modificados (por hash) y se eliminan los
// que ya no existen. Un archivo que no se puede leer genera un aviso, no un
// error, y conserva su versión indexada.
func (l *Library) Index(ctx context.Context) (IndexReport, error) {
	var rep IndexReport
	known, err := l.store.Hashes(ctx)
	if err != nil {
		return rep, err
	}
	batch, err := l.store.Begin(ctx)
	if err != nil {
		return rep, err
	}
	defer batch.Rollback()

	seen := map[model.DocKey]bool{}
	var unreadable []model.DocKey // rutas (archivo o carpeta) que no se pudieron leer
	for _, src := range l.cfg.Sources {
		visit := func(d model.Document) error {
			key := model.DocKey{Source: d.Source, Path: d.Path}
			seen[key] = true
			oldHash, existed := known[key]
			switch {
			case existed && oldHash == d.Hash:
				rep.Unchanged++
				return nil
			case existed:
				rep.Modified++
			default:
				rep.Added++
			}
			return batch.Replace(ctx, d)
		}
		warn := func(path string, err error) {
			// No poder leer algo no es que se haya borrado: lo indexado bajo
			// esa ruta (el propio archivo, o todo lo que cuelga de una carpeta)
			// se conserva.
			unreadable = append(unreadable, model.DocKey{Source: src.Name, Path: path})
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("%s: %s: %v", src.Name, path, err))
		}
		if err := source.Walk(src, visit, warn); err != nil {
			return IndexReport{}, err
		}
	}

	for key := range known {
		if seen[key] || underAny(key, unreadable) {
			continue
		}
		if err := batch.Delete(ctx, key); err != nil {
			return IndexReport{}, err
		}
		rep.Deleted++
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

// underAny indica si key es una de las rutas de roots o cuelga de alguna de
// ellas. La ruta "." es la raíz de la Fuente y lo abarca todo.
func underAny(key model.DocKey, roots []model.DocKey) bool {
	for _, r := range roots {
		if r.Source != key.Source {
			continue
		}
		if r.Path == "." || r.Path == key.Path || strings.HasPrefix(key.Path, r.Path+"/") {
			return true
		}
	}
	return false
}
