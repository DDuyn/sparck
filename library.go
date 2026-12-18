// Package library es la fachada pública: abre un índice, indexa Fuentes
// de Markdown y busca sobre ellas.
package library

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
	_ "modernc.org/sqlite"
)

// Library es una biblioteca abierta sobre un índice SQLite.
type Library struct {
	cfg Config
	db  *sql.DB
}

// IndexReport resume el resultado de indexar.
type IndexReport struct {
	Added int
}

// Result es un Documento encontrado por la búsqueda.
type Result struct {
	Source string
	Path   string
	Score  float64
}

// Open abre (o crea) el índice y deja la biblioteca lista para usar.
func Open(cfg Config) (*Library, error) {
	cfg = cfg.withDefaults()
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(cfg.Index.Path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", cfg.Index.Path)
	if err != nil {
		return nil, err
	}
	schema := `
CREATE TABLE IF NOT EXISTS documents (
	id INTEGER PRIMARY KEY,
	source TEXT NOT NULL,
	rel_path TEXT NOT NULL,
	content TEXT NOT NULL,
	UNIQUE(source, rel_path)
);
CREATE VIRTUAL TABLE IF NOT EXISTS documents_fts USING fts5(
	content, tokenize = 'unicode61 remove_diacritics 2'
);`
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("init schema: %w", err)
	}
	return &Library{cfg: cfg, db: db}, nil
}

// Close libera el índice.
func (l *Library) Close() error { return l.db.Close() }

// Index recorre las Fuentes y guarda los Documentos en el índice.
func (l *Library) Index(ctx context.Context) (IndexReport, error) {
	var rep IndexReport
	for _, src := range l.cfg.Sources {
		err := filepath.WalkDir(src.Path, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(src.Path, p)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			if d.IsDir() {
				// "x/_" permite que patrones `**/x/**` descarten la carpeta entera.
				if rel != "." && matchAny(src.Exclude, rel+"/_") {
					return filepath.SkipDir
				}
				return nil
			}
			if !matchAny(src.Include, rel) || matchAny(src.Exclude, rel) {
				return nil
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			res, err := l.db.ExecContext(ctx,
				`INSERT OR REPLACE INTO documents(source, rel_path, content) VALUES(?,?,?)`,
				src.Name, rel, string(data))
			if err != nil {
				return err
			}
			id, _ := res.LastInsertId()
			if _, err := l.db.ExecContext(ctx,
				`INSERT OR REPLACE INTO documents_fts(rowid, content) VALUES(?,?)`, id, string(data)); err != nil {
				return err
			}
			rep.Added++
			return nil
		})
		if err != nil {
			return rep, err
		}
	}
	return rep, nil
}

// Search busca texto completo y devuelve los Documentos coincidentes.
func (l *Library) Search(ctx context.Context, query string) ([]Result, error) {
	rows, err := l.db.QueryContext(ctx, `
SELECT d.source, d.rel_path, -bm25(documents_fts)
FROM documents_fts JOIN documents d ON d.id = documents_fts.rowid
WHERE documents_fts MATCH ?
ORDER BY bm25(documents_fts)`, ftsQuery(query))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Result
	for rows.Next() {
		var r Result
		if err := rows.Scan(&r.Source, &r.Path, &r.Score); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ftsQuery convierte texto libre en una consulta FTS5 segura (AND de términos).
func ftsQuery(q string) string {
	var terms []string
	for _, f := range strings.Fields(q) {
		terms = append(terms, `"`+strings.ReplaceAll(f, `"`, `""`)+`"`)
	}
	return strings.Join(terms, " ")
}

func matchAny(patterns []string, name string) bool {
	for _, p := range patterns {
		if ok, _ := doublestar.Match(p, name); ok {
			return true
		}
	}
	return false
}
