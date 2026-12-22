package store

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"

	"github.com/dduyn/sparck/internal/model"
)

// Counts devuelve cuántos Documentos y Fragmentos hay indexados.
func (s *Store) Counts(ctx context.Context) (documents, chunks int, err error) {
	err = s.db.QueryRowContext(ctx, query("counts")).Scan(&documents, &chunks)
	return documents, chunks, err
}

// PendingChunks devuelve hasta limit Fragmentos sin vector del modelo dado (los
// que no tienen ninguno, o solo uno de otro modelo), en orden estable.
func (s *Store) PendingChunks(ctx context.Context, modelName string, limit int) ([]model.PendingChunk, error) {
	rows, err := s.db.QueryContext(ctx, query("pending_chunks"), modelName, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.PendingChunk
	for rows.Next() {
		var c model.PendingChunk
		if err := rows.Scan(&c.ID, &c.Title, &c.Breadcrumb, &c.Content); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CountPending devuelve cuántos Fragmentos no tienen vector del modelo dado.
func (s *Store) CountPending(ctx context.Context, modelName string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, query("count_pending"), modelName).Scan(&n)
	return n, err
}

// CountEmbedded devuelve cuántos Fragmentos tienen vector del modelo dado.
func (s *Store) CountEmbedded(ctx context.Context, modelName string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, query("count_embedded"), modelName).Scan(&n)
	return n, err
}

// SaveEmbeddings guarda los vectores del modelo dado, en una sola transacción;
// un Fragmento que ya tenía vector (de cualquier modelo) lo sustituye. Un
// vector cuyo Fragmento ya no existe, o cambió de contenido mientras se
// calculaba, se descarta (y el Fragmento, si existe, sigue pendiente).
func (s *Store) SaveEmbeddings(ctx context.Context, modelName string, items []model.ChunkEmbedding) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, query("save_embedding"))
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, it := range items {
		if _, err := stmt.ExecContext(ctx, it.Chunk.ID, modelName, len(it.Vector), encodeVector(it.Vector),
			it.Chunk.Content, it.Chunk.Breadcrumb); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DropOtherModels borra los vectores que no son del modelo dado: al cambiar de
// modelo los anteriores no sirven y se recalculan.
func (s *Store) DropOtherModels(ctx context.Context, modelName string) error {
	_, err := s.db.ExecContext(ctx, query("drop_other_models"), modelName)
	return err
}

// Vectors devuelve los vectores del modelo dado de los Fragmentos que cumplen
// los filtros.
func (s *Store) Vectors(ctx context.Context, modelName string, f model.Filters) ([]model.ChunkVector, error) {
	rows, err := s.db.QueryContext(ctx, query("vectors"), modelName, f.Source, f.Type, f.SpecID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.ChunkVector
	for rows.Next() {
		var v model.ChunkVector
		var blob []byte
		if err := rows.Scan(&v.ChunkID, &blob); err != nil {
			return nil, err
		}
		if v.Vector, err = decodeVector(blob); err != nil {
			return nil, fmt.Errorf("store: vector of chunk %d: %w", v.ChunkID, err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// ChunkHits devuelve los Fragmentos con los ids dados, con su Documento y como
// snippet el arranque de su texto (sin marcas de coincidencia), indexados por
// id. Los ids que no existen no aparecen.
func (s *Store) ChunkHits(ctx context.Context, ids []int64) (map[int64]model.ChunkHit, error) {
	arr, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, query("chunk_hits"), string(arr))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[int64]model.ChunkHit, len(ids))
	for rows.Next() {
		var ch model.ChunkHit
		var fm string
		h := &ch.Hit
		if err := rows.Scan(&ch.ChunkID, &h.Source, &h.Path, &h.Type, &h.Title, &h.SpecID, &h.SpecSlug, &fm,
			&h.Breadcrumb, &h.Anchor, &ch.RawSnippet); err != nil {
			return nil, err
		}
		h.Frontmatter = decodeFrontmatter(fm)
		out[ch.ChunkID] = ch
	}
	return out, rows.Err()
}

// ChunkContents devuelve el texto completo de los Fragmentos por id.
func (s *Store) ChunkContents(ctx context.Context, ids []int64) (map[int64]string, error) {
	arr, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, query("chunk_contents"), string(arr))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[int64]string, len(ids))
	for rows.Next() {
		var id int64
		var content string
		if err := rows.Scan(&id, &content); err != nil {
			return nil, err
		}
		out[id] = content
	}
	return out, rows.Err()
}

// encodeVector serializa un vector como float32 en little-endian.
func encodeVector(v []float32) []byte {
	b := make([]byte, 4*len(v))
	for i, x := range v {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(x))
	}
	return b
}

func decodeVector(b []byte) ([]float32, error) {
	if len(b)%4 != 0 {
		return nil, fmt.Errorf("%d bytes is not a whole number of float32", len(b))
	}
	v := make([]float32, len(b)/4)
	for i := range v {
		v[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return v, nil
}
