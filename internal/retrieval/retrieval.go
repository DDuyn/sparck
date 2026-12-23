// Package retrieval orquesta la búsqueda híbrida: pide al índice los Fragmentos
// que coinciden por texto y, si hay Proveedor de embeddings, los más parecidos
// por significado; después los fusiona (RRF) y agrupa por Documento con el
// paquete puro search.
package retrieval

import (
	"context"
	"errors"
	"strings"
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

// questionEmbedTimeout es el de una pregunta al Bibliotecario: es mayor porque
// Ollama puede tener que alternar entre el modelo que responde y el de
// embeddings.
const questionEmbedTimeout = 30 * time.Second

// Store es lo que la búsqueda necesita del índice.
type Store interface {
	SearchChunks(ctx context.Context, text string, f model.Filters) ([]model.ChunkHit, error)
	SearchAnyWord(ctx context.Context, words []string, f model.Filters) ([]model.ChunkHit, error)
	ChunkContents(ctx context.Context, ids []int64) (map[int64]string, error)
	Vectors(ctx context.Context, model string, f model.Filters) ([]model.ChunkVector, error)
	ChunkHits(ctx context.Context, ids []int64) (map[int64]model.ChunkHit, error)
	Get(ctx context.Context, k model.DocKey) (model.Document, error)
}

// Embedder convierte textos en vectores: es lo que la búsqueda necesita del
// Proveedor de embeddings.
type Embedder interface {
	Model() string
	Embed(ctx context.Context, texts []string) ([][]float32, error)
}

// Searcher busca en el índice.
type Searcher struct {
	store    Store
	embedder func() Embedder // el Proveedor vigente, que decide su dueño; nil o un resultado nil: solo texto
}

// New crea un Searcher. embedder devuelve el Proveedor vigente en cada
// búsqueda; con nil, o si devuelve nil, la búsqueda es solo de texto.
func New(st Store, embedder func() Embedder) *Searcher {
	return &Searcher{store: st, embedder: embedder}
}

// HasDocument dice si el Documento k está en el índice.
func (s *Searcher) HasDocument(ctx context.Context, k model.DocKey) (bool, error) {
	_, err := s.store.Get(ctx, k)
	if errors.Is(err, model.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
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
	var embedder Embedder
	if s.embedder != nil {
		embedder = s.embedder()
	}
	if embedder == nil || strings.TrimSpace(query) == "" {
		return search.GroupByDocument(text), nil
	}
	semantic, _ := s.semanticHits(ctx, embedder, query, f, queryEmbedTimeout)
	if len(semantic) == 0 {
		return search.GroupByDocument(text), nil
	}
	if len(text) > Candidates {
		text = text[:Candidates]
	}
	return search.GroupByDocument(search.Fuse(text, semantic)), nil
}

// Passages devuelve los Fragmentos (como mucho limit, del más relevante al
// menos, sin agrupar por Documento) que hablan de una pregunta en lenguaje
// natural: por texto basta con que contengan alguna de sus palabras relevantes.
// semantic es false si no se pudo buscar también por significado.
func (s *Searcher) Passages(ctx context.Context, question string, f model.Filters, limit int) (passages []model.Passage, semantic bool, err error) {
	var text []model.ChunkHit
	if words := search.Keywords(question); len(words) > 0 {
		if text, err = s.store.SearchAnyWord(ctx, words, f); err != nil {
			return nil, false, err
		}
	}
	if len(text) > Candidates {
		text = text[:Candidates]
	}
	var near []model.ChunkHit
	if s.embedder != nil {
		if embedder := s.embedder(); embedder != nil {
			near, semantic = s.semanticHits(ctx, embedder, question, f, questionEmbedTimeout)
		}
	}
	hits := search.Fuse(text, near)
	if len(hits) > limit {
		hits = hits[:limit]
	}
	if len(hits) == 0 {
		return nil, semantic, nil
	}
	ids := make([]int64, len(hits))
	for i, h := range hits {
		ids[i] = h.ChunkID
	}
	contents, err := s.store.ChunkContents(ctx, ids)
	if err != nil {
		return nil, false, err
	}
	for _, h := range hits {
		content, ok := contents[h.ChunkID]
		if !ok { // reindexado entre la búsqueda y la lectura
			continue
		}
		passages = append(passages, model.Passage{
			Source: h.Hit.Source, Path: h.Hit.Path, Title: h.Hit.Title,
			Breadcrumb: h.Hit.Breadcrumb, Anchor: h.Hit.Anchor, Content: content,
		})
	}
	return passages, semantic, nil
}

// semanticHits devuelve los Fragmentos más parecidos a la consulta según el
// Proveedor y true, o false si no se puede (sin vectores, Proveedor caído o
// lento): la búsqueda semántica es un añadido, nunca una causa de error.
func (s *Searcher) semanticHits(ctx context.Context, embedder Embedder, query string, f model.Filters, timeout time.Duration) ([]model.ChunkHit, bool) {
	// Primero los vectores: sin ninguno con el que comparar no hay que molestar
	// al Proveedor (y un Proveedor colgado no retrasa las búsquedas mientras
	// todavía no hay nada calculado).
	candidates, err := s.store.Vectors(ctx, embedder.Model(), f)
	if err != nil || len(candidates) == 0 {
		return nil, false
	}
	qctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	vecs, err := embedder.Embed(qctx, []string{query})
	if err != nil || len(vecs) != 1 {
		return nil, false
	}
	nearest := search.Nearest(vecs[0], candidates, Candidates)
	if len(nearest) == 0 {
		return nil, true
	}
	ids := make([]int64, len(nearest))
	for i, n := range nearest {
		ids[i] = n.ChunkID
	}
	byID, err := s.store.ChunkHits(ctx, ids)
	if err != nil {
		return nil, false
	}
	out := make([]model.ChunkHit, 0, len(nearest))
	for _, n := range nearest {
		if h, ok := byID[n.ChunkID]; ok {
			h.Hit.Score = n.Score
			out = append(out, h)
		}
	}
	return out, true
}
