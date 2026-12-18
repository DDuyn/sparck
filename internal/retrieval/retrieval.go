// Package retrieval orquesta la búsqueda híbrida: pide al índice los Fragmentos
// que coinciden por texto y, si hay Proveedor de embeddings, los más parecidos
// por significado; después los fusiona (RRF) y agrupa por Documento con el
// paquete puro search.
package retrieval

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/dduyn/sparck/internal/model"
	"github.com/dduyn/sparck/internal/search"
)

// Candidates es el nº de Fragmentos que aporta cada lista (texto y semántica)
// a la fusión.
const Candidates = 50

// queryEmbedTimeout acota lo que puede tardar el Proveedor en embeber una
// consulta: pasado ese tiempo la búsqueda sigue solo con texto.
const queryEmbedTimeout = 3 * time.Second

// Store es lo que la búsqueda necesita del índice.
type Store interface {
	SearchChunks(ctx context.Context, text string, f model.Filters) ([]model.ChunkHit, error)
	Vectors(ctx context.Context, model string, f model.Filters) ([]model.ChunkVector, error)
	ChunkHits(ctx context.Context, ids []int64) (map[int64]model.ChunkHit, error)
}

// Embedder convierte textos en vectores: es lo que la búsqueda necesita del
// Proveedor de embeddings.
type Embedder interface {
	Model() string
	Embed(ctx context.Context, texts []string) ([][]float32, error)
}

// Searcher busca en el índice.
type Searcher struct {
	store Store

	mu       sync.RWMutex
	embedder Embedder // nil: solo texto
}

// New crea un Searcher. Con embedder nil la búsqueda es solo de texto.
func New(st Store, e Embedder) *Searcher {
	return &Searcher{store: st, embedder: e}
}

// SetEmbedder cambia el Proveedor con el que se embeben las consultas (nil:
// solo texto). Las búsquedas en curso terminan con el anterior.
func (s *Searcher) SetEmbedder(e Embedder) {
	s.mu.Lock()
	s.embedder = e
	s.mu.Unlock()
}

// Search devuelve, del más relevante al menos, los Documentos que cumplen los
// filtros, cada uno representado por su mejor Fragmento.
//
// Siempre busca por texto. Si hay Proveedor y vectores calculados, añade los
// Fragmentos más parecidos por significado y fusiona ambas listas (las
// Candidates primeras de cada una). Si la semántica no está disponible (sin
// Proveedor, sin vectores, Proveedor caído o lento) la búsqueda es solo de
// texto, sin error.
func (s *Searcher) Search(ctx context.Context, query string, f model.Filters) ([]model.Hit, error) {
	text, err := s.store.SearchChunks(ctx, query, f)
	if err != nil {
		return nil, err
	}
	s.mu.RLock()
	embedder := s.embedder
	s.mu.RUnlock()
	if embedder == nil || strings.TrimSpace(query) == "" {
		return search.GroupByDocument(text), nil
	}
	semantic := s.semanticHits(ctx, embedder, query, f)
	if len(semantic) == 0 {
		return search.GroupByDocument(text), nil
	}
	if len(text) > Candidates {
		text = text[:Candidates]
	}
	return search.GroupByDocument(search.Fuse(text, semantic)), nil
}

// semanticHits devuelve los Fragmentos más parecidos a la consulta según el
// Proveedor, o nil si no se puede (sin vectores, Proveedor caído o lento): la
// búsqueda semántica es un añadido, nunca una causa de error.
func (s *Searcher) semanticHits(ctx context.Context, embedder Embedder, query string, f model.Filters) []model.ChunkHit {
	// Primero los vectores: sin ninguno con el que comparar no hay que molestar
	// al Proveedor (y un Proveedor colgado no retrasa las búsquedas mientras
	// todavía no hay nada calculado).
	candidates, err := s.store.Vectors(ctx, embedder.Model(), f)
	if err != nil || len(candidates) == 0 {
		return nil
	}
	qctx, cancel := context.WithTimeout(ctx, queryEmbedTimeout)
	defer cancel()
	vecs, err := embedder.Embed(qctx, []string{query})
	if err != nil || len(vecs) != 1 {
		return nil
	}
	nearest := search.Nearest(vecs[0], candidates, Candidates)
	if len(nearest) == 0 {
		return nil
	}
	ids := make([]int64, len(nearest))
	for i, n := range nearest {
		ids[i] = n.ChunkID
	}
	byID, err := s.store.ChunkHits(ctx, ids)
	if err != nil {
		return nil
	}
	out := make([]model.ChunkHit, 0, len(nearest))
	for _, n := range nearest {
		if h, ok := byID[n.ChunkID]; ok {
			h.Hit.Score = n.Score
			out = append(out, h)
		}
	}
	return out
}
