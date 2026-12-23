package store

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/dduyn/sparck/internal/model"
)

//go:embed conversation_migrations/*.sql
var conversationMigrationFiles embed.FS

// Conversations es el archivo de las conversaciones guardadas. Va aparte del
// índice, que se puede borrar y rehacer.
type Conversations struct {
	db      *sql.DB
	purging sync.Mutex // dos checkpoints a la vez no esperan turno: fallan
}

// OpenConversations abre (o crea) el archivo en path, legible solo por su dueño,
// y aplica sus migraciones pendientes. Un archivo dañado se rechaza sin tocarlo:
// la limpieza posterior lo reharía.
func OpenConversations(path string) (*Conversations, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	// Se crea antes que SQLite, que además copia estos permisos a sus -wal y -shm.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return nil, err
	}
	if err := checkIntegrity(path); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		return nil, err
	}
	if err := migrate(db, conversationMigrationFiles, "conversation_migrations"); err != nil {
		db.Close()
		return nil, err
	}
	return &Conversations{db: db}, nil
}

// checkIntegrity falla si SQLite no da el archivo por sano. Mira con una
// conexión de solo lectura: al cerrarse, una de escritura vuelca el -wal pendiente
// en el archivo y lo borra.
func checkIntegrity(path string) error {
	db, err := sql.Open("sqlite", readOnlyDSN(path))
	if err != nil {
		return err
	}
	defer db.Close()
	var result string
	if err := db.QueryRow(query("quick_check")).Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return fmt.Errorf("store: damaged file: %s", result)
	}
	return nil
}

// Close libera el archivo.
func (c *Conversations) Close() error { return c.db.Close() }

// Append añade t a la conversación number y devuelve su número. Si no existe
// (number 0 o ya borrada), crea otra.
func (c *Conversations) Append(ctx context.Context, number int64, t model.SavedTurn) (int64, error) {
	passages, err := json.Marshal(t.Passages)
	if err != nil {
		return 0, fmt.Errorf("store: passages: %w", err)
	}
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	var exists bool
	if err := tx.QueryRowContext(ctx, query("conversation_exists"), number).Scan(&exists); err != nil {
		return 0, err
	}
	if !exists {
		if err := tx.QueryRowContext(ctx, query("insert_conversation")).Scan(&number); err != nil {
			return 0, err
		}
	}
	if _, err := tx.ExecContext(ctx, query("insert_turn"), number, t.Question, t.Reply, string(passages), t.Asked.Unix()); err != nil {
		return 0, err
	}
	return number, tx.Commit()
}

// Turns devuelve las preguntas de la conversación number en su orden, o
// model.ErrNotFound si no existe.
func (c *Conversations) Turns(ctx context.Context, number int64) ([]model.SavedTurn, error) {
	rows, err := c.db.QueryContext(ctx, query("list_turns"), number)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.SavedTurn
	for rows.Next() {
		var t model.SavedTurn
		var passages string
		var asked int64
		if err := rows.Scan(&t.Question, &t.Reply, &passages, &asked); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(passages), &t.Passages); err != nil {
			return nil, fmt.Errorf("store: passages: %w", err)
		}
		t.Asked = time.Unix(asked, 0)
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, model.ErrNotFound
	}
	return out, nil
}

// List devuelve las conversaciones, la de Respuesta más reciente primero.
func (c *Conversations) List(ctx context.Context) ([]model.ConversationSummary, error) {
	rows, err := c.db.QueryContext(ctx, query("list_conversations"))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.ConversationSummary
	for rows.Next() {
		var s model.ConversationSummary
		var asked int64
		if err := rows.Scan(&s.Number, &s.Question, &asked); err != nil {
			return nil, err
		}
		s.LastAsked = time.Unix(asked, 0)
		out = append(out, s)
	}
	return out, rows.Err()
}

// Delete borra la conversación number, sin dejar su texto en disco; si no
// existe, no pasa nada.
func (c *Conversations) Delete(ctx context.Context, number int64) error {
	return c.erase(ctx, []string{"delete_turns", "delete_conversation"}, number)
}

// DeleteAll borra todas las conversaciones, sin dejar su texto en disco.
func (c *Conversations) DeleteAll(ctx context.Context) error {
	return c.erase(ctx, []string{"delete_all_turns", "delete_all_conversations"})
}

// erase ejecuta en una transacción las consultas de borrado y limpia el archivo.
// Una vez pedido, llega hasta el final aunque quien lo pidió se vaya.
func (c *Conversations) erase(ctx context.Context, queries []string, args ...any) error {
	ctx = context.WithoutCancel(ctx)
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, name := range queries {
		if _, err := tx.ExecContext(ctx, query(name), args...); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return c.Purge(ctx)
}

// Purge quita del disco lo ya borrado: VACUUM rehace el archivo solo con lo que
// queda y el checkpoint vuelca y vacía el -wal, que guarda las versiones
// anteriores de sus páginas.
func (c *Conversations) Purge(ctx context.Context) error {
	c.purging.Lock()
	defer c.purging.Unlock()
	if _, err := c.db.ExecContext(ctx, query("vacuum")); err != nil {
		return err
	}
	var busy, frames, moved int
	if err := c.db.QueryRowContext(ctx, query("truncate_wal")).Scan(&busy, &frames, &moved); err != nil {
		return err
	}
	if busy != 0 {
		return fmt.Errorf("store: the deleted text is still in the file: it is in use")
	}
	return nil
}
