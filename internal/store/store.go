// Package store es el único paquete que conoce SQLite. Su interfaz habla en
// términos de dominio; el SQL vive en archivos embebidos (migrations/ y
// queries/).
package store

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/dduyn/sparck/internal/model"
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
	db, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		return nil, err
	}
	if err := migrate(db, migrationFiles, "migrations"); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

// Close libera el índice.
func (s *Store) Close() error { return s.db.Close() }

// dsn convierte la ruta del índice en la cadena de conexión. Dos ajustes por
// conexión, porque mientras se indexa un trabajador en segundo plano escribe
// embeddings y la web busca a la vez:
//   - journal_mode=WAL: los lectores no esperan a quien escribe.
//   - busy_timeout: dos escritores a la vez esperan turno en lugar de fallar con
//     "database is locked".
//
// Y por transacción: _txlock=immediate toma el bloqueo de escritura en el BEGIN,
// donde sí se respeta busy_timeout. Con BEGIN diferido, una transacción que
// empieza leyendo y luego escribe falla con SQLITE_BUSY al instante en WAL si
// otro escritor confirmó entre medias.
func dsn(path string) string {
	return fileURI(path) + "?_txlock=immediate&_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)"
}

// readOnlyDSN es la cadena de conexión para mirar un archivo sin escribir en él.
func readOnlyDSN(path string) string {
	return fileURI(path) + "?mode=ro&_pragma=busy_timeout(10000)"
}

func fileURI(path string) string {
	return "file:" + strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(filepath.ToSlash(path))
}

// migrate aplica en orden las migraciones de la carpeta dir con número mayor que
// PRAGMA user_version, cada una en su propia transacción.
func migrate(db *sql.DB, files embed.FS, dir string) error {
	var current int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&current); err != nil {
		return err
	}
	entries, err := files.ReadDir(dir)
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
		body, err := files.ReadFile(dir + "/" + name)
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

// List devuelve todos los Documentos indexados sin su contenido ni Fragmentos
// (Source, Path, Type, Title, SpecID, SpecSlug y ModTime), para construir las
// vistas de navegación.
func (s *Store) List(ctx context.Context) ([]model.Document, error) {
	rows, err := s.db.QueryContext(ctx, query("list_documents"))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Document
	for rows.Next() {
		var d model.Document
		var mtime int64
		if err := rows.Scan(&d.Source, &d.Path, &d.Type, &d.Title, &d.SpecID, &d.SpecSlug, &mtime); err != nil {
			return nil, err
		}
		if mtime != 0 { // 0 = fecha desconocida (fila anterior a la migración 0004)
			d.ModTime = time.Unix(mtime, 0)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Get devuelve un Documento con su contenido y metadatos (sin Fragmentos), o
// model.ErrNotFound si no está indexado.
func (s *Store) Get(ctx context.Context, k model.DocKey) (model.Document, error) {
	d := model.Document{Source: k.Source, Path: k.Path}
	var fm string
	err := s.db.QueryRowContext(ctx, query("get_document"), k.Source, k.Path).
		Scan(&d.Content, &d.Type, &d.Title, &d.SpecID, &d.SpecSlug, &fm)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Document{}, model.ErrNotFound
	}
	if err != nil {
		return model.Document{}, err
	}
	d.Frontmatter = decodeFrontmatter(fm)
	return d, nil
}

// Backlinks devuelve los Documentos de la misma Fuente que enlazan al de la
// clave k, por ruta.
func (s *Store) Backlinks(ctx context.Context, k model.DocKey) ([]model.DocRef, error) {
	rows, err := s.db.QueryContext(ctx, query("backlinks"), k.Source, k.Path)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.DocRef
	for rows.Next() {
		var r model.DocRef
		if err := rows.Scan(&r.Source, &r.Path, &r.Type, &r.Title); err != nil {
			return nil, err
		}
		out = append(out, r)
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

// Replace inserta el Documento con sus Fragmentos y enlaces, o sustituye todo lo
// que tenía la misma Fuente y ruta.
func (b *Batch) Replace(ctx context.Context, d model.Document) error {
	fm := []byte("{}")
	if d.Frontmatter != nil {
		var err error
		if fm, err = json.Marshal(d.Frontmatter); err != nil {
			return fmt.Errorf("store: frontmatter of %s: %w", d.Path, err)
		}
	}
	for _, q := range []string{"delete_chunks", "delete_links"} {
		if _, err := b.tx.ExecContext(ctx, query(q), d.Source, d.Path); err != nil {
			return err
		}
	}
	var id int64
	err := b.tx.QueryRowContext(ctx, query("upsert_document"),
		d.Source, d.Path, d.Content, d.Hash, d.Type, d.Title, d.SpecID, d.SpecSlug, string(fm), unixOrZero(d.ModTime)).Scan(&id)
	if err != nil {
		return err
	}
	for _, target := range d.Links {
		if _, err := b.tx.ExecContext(ctx, query("insert_link"), id, target); err != nil {
			return err
		}
	}
	stmt, err := b.tx.PrepareContext(ctx, query("insert_chunk"))
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, c := range d.Chunks {
		if _, err := stmt.ExecContext(ctx, id, c.Ord, c.Breadcrumb, c.Anchor, c.Content, c.Tokens); err != nil {
			return err
		}
	}
	return nil
}

// Delete elimina el Documento, sus Fragmentos y sus enlaces del índice.
func (b *Batch) Delete(ctx context.Context, k model.DocKey) error {
	for _, q := range []string{"delete_chunks", "delete_links"} {
		if _, err := b.tx.ExecContext(ctx, query(q), k.Source, k.Path); err != nil {
			return err
		}
	}
	_, err := b.tx.ExecContext(ctx, query("delete_document"), k.Source, k.Path)
	return err
}

// Commit confirma el lote.
func (b *Batch) Commit() error { return b.tx.Commit() }

// Rollback descarta el lote; es seguro llamarlo tras Commit.
func (b *Batch) Rollback() { _ = b.tx.Rollback() }

// SearchChunks busca texto completo y devuelve, del más relevante al menos,
// todos los Fragmentos que cumplen los filtros. Una consulta vacía no devuelve
// nada. Agrupar por Documento es cosa del paquete search; no se limita aquí el
// nº de Fragmentos para que un Documento con muchas secciones coincidentes no
// deje fuera a los demás.
func (s *Store) SearchChunks(ctx context.Context, text string, f model.Filters) ([]model.ChunkHit, error) {
	return s.searchChunks(ctx, matchExpr(text), f)
}

// SearchAnyWord es SearchChunks para los Fragmentos que contienen cualquiera de
// words, no todas.
func (s *Store) SearchAnyWord(ctx context.Context, words []string, f model.Filters) ([]model.ChunkHit, error) {
	quoted := make([]string, len(words))
	for i, w := range words {
		quoted[i] = quote(w)
	}
	return s.searchChunks(ctx, strings.Join(quoted, " OR "), f)
}

func (s *Store) searchChunks(ctx context.Context, q string, f model.Filters) ([]model.ChunkHit, error) {
	if q == "" {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx, query("search_chunks"),
		q, f.Source, f.Type, f.SpecID, model.MatchStart, model.MatchEnd)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.ChunkHit
	for rows.Next() {
		var ch model.ChunkHit
		var fm string
		h := &ch.Hit
		if err := rows.Scan(&ch.ChunkID, &h.Source, &h.Path, &h.Type, &h.Title, &h.SpecID, &h.SpecSlug, &fm,
			&h.Breadcrumb, &h.Anchor, &h.Score, &ch.RawSnippet); err != nil {
			return nil, err
		}
		h.Frontmatter = decodeFrontmatter(fm)
		out = append(out, ch)
	}
	return out, rows.Err()
}

// matchExpr convierte texto libre en una expresión FTS5 segura: cada palabra
// entre comillas (sin operadores), todas obligatorias.
func matchExpr(text string) string {
	words := strings.Fields(text)
	for i, w := range words {
		words[i] = quote(w)
	}
	return strings.Join(words, " ")
}

// quote convierte una palabra en una cadena FTS5, sin operadores.
func quote(word string) string { return `"` + strings.ReplaceAll(word, `"`, `""`) + `"` }

// unixOrZero convierte una fecha a segundos Unix; una fecha desconocida (el
// valor cero de time.Time) se guarda como 0.
func unixOrZero(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

// decodeFrontmatter lee el frontmatter guardado como JSON; si no se puede,
// devuelve un mapa vacío (nunca nil).
func decodeFrontmatter(raw string) map[string]any {
	var fm map[string]any
	if err := json.Unmarshal([]byte(raw), &fm); err != nil || fm == nil {
		return map[string]any{}
	}
	return fm
}
