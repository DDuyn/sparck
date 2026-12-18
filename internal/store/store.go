// Package store es el único paquete que conoce SQLite. Su interfaz habla en
// términos de dominio; el SQL vive en archivos embebidos (migrations/ y
// queries/).
package store

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	_ "modernc.org/sqlite"

	"github.com/DDuyn-ENC/library/internal/model"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

//go:embed queries/*.sql
var queryFiles embed.FS

// Store es el índice persistente.
type Store struct {
	db *sql.DB
}

// Open abre (o crea) el índice en path y aplica las migraciones pendientes.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

// Close libera el índice.
func (s *Store) Close() error { return s.db.Close() }

// migrate aplica en orden las migraciones con número mayor que
// PRAGMA user_version, cada una en su propia transacción.
func migrate(db *sql.DB) error {
	var current int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&current); err != nil {
		return err
	}
	entries, err := migrationFiles.ReadDir("migrations")
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)

	for _, name := range names {
		n, err := strconv.Atoi(strings.SplitN(name, "_", 2)[0])
		if err != nil {
			return fmt.Errorf("store: migration %q: name must start with a number", name)
		}
		if n <= current {
			continue
		}
		body, err := migrationFiles.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(string(body)); err != nil {
			tx.Rollback()
			return fmt.Errorf("store: migration %s: %w", name, err)
		}
		// PRAGMA no admite parámetros; n viene del nombre de un archivo embebido.
		if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, n)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

func query(name string) string {
	b, err := queryFiles.ReadFile("queries/" + name + ".sql")
	if err != nil {
		panic(err) // los archivos están embebidos: un fallo es un bug de compilación
	}
	return string(b)
}

// Indexed devuelve lo que el índice recuerda de cada Documento.
func (s *Store) Indexed(ctx context.Context) (map[model.DocKey]model.Indexed, error) {
	rows, err := s.db.QueryContext(ctx, query("list_indexed"))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[model.DocKey]model.Indexed{}
	for rows.Next() {
		var k model.DocKey
		var ix model.Indexed
		if err := rows.Scan(&k.Source, &k.Path, &ix.Hash, &ix.Type); err != nil {
			return nil, err
		}
		out[k] = ix
	}
	return out, rows.Err()
}

// Batch agrupa escrituras en una única transacción atómica.
type Batch struct {
	tx *sql.Tx
}

// Begin abre un lote de escrituras. Hay que terminarlo con Commit o Rollback.
func (s *Store) Begin(ctx context.Context) (*Batch, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	return &Batch{tx: tx}, nil
}

// Replace inserta el Documento o sustituye el que tenía la misma Fuente y ruta.
func (b *Batch) Replace(ctx context.Context, d model.Document) error {
	fm, err := json.Marshal(d.Frontmatter)
	if err != nil || d.Frontmatter == nil {
		fm = []byte("{}")
	}
	_, err = b.tx.ExecContext(ctx, query("upsert_document"),
		d.Source, d.Path, d.Content, d.Hash, d.Type, d.Title, d.SpecID, d.SpecSlug, string(fm))
	return err
}

// Delete elimina el Documento (y todo lo derivado de él) del índice.
func (b *Batch) Delete(ctx context.Context, k model.DocKey) error {
	_, err := b.tx.ExecContext(ctx, query("delete_document"), k.Source, k.Path)
	return err
}

// Commit confirma el lote.
func (b *Batch) Commit() error { return b.tx.Commit() }

// Rollback descarta el lote; es seguro llamarlo tras Commit.
func (b *Batch) Rollback() { _ = b.tx.Rollback() }

// SearchText busca texto completo y devuelve los Documentos coincidentes que
// cumplen los filtros, los más relevantes primero. Una consulta vacía no
// devuelve nada.
func (s *Store) SearchText(ctx context.Context, text string, f model.Filters) ([]model.Hit, error) {
	q := matchExpr(text)
	if q == "" {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx, query("search_text"), q, f.Source, f.Type, f.SpecID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Hit
	for rows.Next() {
		var h model.Hit
		var fm string
		if err := rows.Scan(&h.Source, &h.Path, &h.Score, &h.Type, &h.Title, &h.SpecID, &h.SpecSlug, &fm); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(fm), &h.Frontmatter); err != nil || h.Frontmatter == nil {
			h.Frontmatter = map[string]any{}
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// matchExpr convierte texto libre en una expresión FTS5 segura: cada palabra
// entre comillas (sin operadores), todas obligatorias.
func matchExpr(text string) string {
	words := strings.Fields(text)
	for i, w := range words {
		words[i] = `"` + strings.ReplaceAll(w, `"`, `""`) + `"`
	}
	return strings.Join(words, " ")
}
