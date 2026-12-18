// Package search ordena, fusiona, agrupa y presenta los resultados de la
// búsqueda. Es puro: no toca disco ni base de datos.
package search

import (
	"math"
	"slices"
	"strings"

	"github.com/DDuyn-ENC/library/internal/model"
)

// GroupByDocument deja un resultado por Documento: el de su mejor Fragmento.
// hits debe venir ordenado de mejor a peor; el orden se conserva. Dos
// Documentos con la misma ruta en Fuentes distintas son Documentos distintos.
func GroupByDocument(hits []model.ChunkHit) []model.Hit {
	seen := map[model.DocKey]bool{}
	var out []model.Hit
	for _, ch := range hits {
		key := model.DocKey{Source: ch.Hit.Source, Path: ch.Hit.Path}
		if seen[key] {
			continue
		}
		seen[key] = true
		h := ch.Hit
		h.Snippet = ParseSnippet(ch.RawSnippet)
		out = append(out, h)
	}
	return out
}

// ParseSnippet convierte un snippet con marcas model.MatchStart/MatchEnd en
// tramos de texto, para que quien lo muestre decida cómo resaltar (negrita,
// <mark>...) sin tener que interpretar ni escapar nada. Marcas desbalanceadas
// se toleran: una apertura sin cierre resalta hasta el final y un cierre
// suelto se ignora.
func ParseSnippet(raw string) []model.Span {
	var spans []model.Span
	add := func(text string, match bool) {
		// Un cierre suelto (sin apertura) no deja rastro en el texto.
		text = strings.ReplaceAll(text, model.MatchEnd, "")
		if text == "" {
			return
		}
		if n := len(spans); n > 0 && spans[n-1].Match == match {
			spans[n-1].Text += text // une tramos contiguos del mismo tipo
			return
		}
		spans = append(spans, model.Span{Text: text, Match: match})
	}

	rest := raw
	for rest != "" {
		start := strings.Index(rest, model.MatchStart)
		if start < 0 {
			add(rest, false)
			break
		}
		add(rest[:start], false)
		rest = rest[start+len(model.MatchStart):]
		end := strings.Index(rest, model.MatchEnd)
		if end < 0 {
			add(rest, true)
			break
		}
		add(rest[:end], true)
		rest = rest[end+len(model.MatchEnd):]
	}
	return spans
}

// Scored es un Fragmento con su similitud con la consulta.
type Scored struct {
	ChunkID int64
	Score   float64 // coseno, entre 0 (excluido) y 1
}

// Nearest devuelve los k Fragmentos más parecidos a query por similitud
// coseno, de mayor a menor (a igual similitud, por id). Solo cuentan los
// vectores comparables (misma dimensión y no nulos) con similitud positiva: lo
// que no se parece en nada no es un resultado.
func Nearest(query []float32, candidates []model.ChunkVector, k int) []Scored {
	qn := norm(query)
	if qn == 0 || k <= 0 {
		return nil
	}
	var out []Scored
	for _, c := range candidates {
		if len(c.Vector) != len(query) {
			continue
		}
		cn := norm(c.Vector)
		if cn == 0 {
			continue
		}
		var dot float64
		for i, x := range query {
			dot += float64(x) * float64(c.Vector[i])
		}
		if score := dot / (qn * cn); score > 0 {
			out = append(out, Scored{ChunkID: c.ChunkID, Score: score})
		}
	}
	slices.SortFunc(out, func(a, b Scored) int {
		switch {
		case a.Score > b.Score:
			return -1
		case a.Score < b.Score:
			return 1
		case a.ChunkID < b.ChunkID:
			return -1
		case a.ChunkID > b.ChunkID:
			return 1
		}
		return 0
	})
	if len(out) > k {
		out = out[:k]
	}
	return out
}

func norm(v []float32) float64 {
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	return math.Sqrt(sum)
}

// rrfK es la constante de la fusión por rango recíproco: amortigua el peso de
// las primeras posiciones. 60 es el valor habitual.
const rrfK = 60

// Fuse combina varias listas de Fragmentos, cada una ordenada de mejor a peor,
// con fusión por rango recíproco (RRF): cada Fragmento suma 1/(60+posición) por
// cada lista en la que aparece, de modo que los que salen bien en varias
// listas suben sin que importe la escala de las puntuaciones de cada una. De un
// Fragmento presente en varias listas se conserva el de la primera (así el
// resultado de texto, con su snippet resaltado, gana al semántico). El
// resultado va de mayor a menor puntuación (los empates, por orden de aparición)
// y lleva la puntuación fusionada en Hit.Score.
func Fuse(lists ...[]model.ChunkHit) []model.ChunkHit {
	scores := map[int64]float64{}
	first := map[int64]model.ChunkHit{}
	var order []int64
	for _, list := range lists {
		for i, h := range list {
			if _, ok := first[h.ChunkID]; !ok {
				first[h.ChunkID] = h
				order = append(order, h.ChunkID)
			}
			scores[h.ChunkID] += 1 / float64(rrfK+i+1)
		}
	}
	out := make([]model.ChunkHit, 0, len(order))
	for _, id := range order {
		h := first[id]
		h.Hit.Score = scores[id]
		out = append(out, h)
	}
	slices.SortStableFunc(out, func(a, b model.ChunkHit) int {
		switch {
		case a.Hit.Score > b.Hit.Score:
			return -1
		case a.Hit.Score < b.Hit.Score:
			return 1
		}
		return 0
	})
	return out
}
