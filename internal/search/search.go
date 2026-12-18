// Package search agrupa y presenta los resultados de la búsqueda. Es puro: no
// toca disco ni base de datos.
package search

import (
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
		if text == "" {
			return
		}
		// Un cierre suelto (sin apertura) no deja rastro en el texto.
		text = strings.ReplaceAll(text, model.MatchEnd, "")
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
