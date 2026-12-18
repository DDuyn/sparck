package mdparse

import (
	"strings"

	"github.com/DDuyn-ENC/library/internal/model"
)

const (
	// BreadcrumbSep separa los niveles de la ruta de encabezados.
	BreadcrumbSep = " › "

	// MaxChunkTokens es el tamaño (estimado) a partir del cual una sección se
	// parte en varios Fragmentos. Un Fragmento puede pasarse de este tamaño
	// hasta en OverlapTokens (el solape que arrastra del anterior).
	MaxChunkTokens = 800

	// OverlapTokens es el tamaño máximo del solape entre Fragmentos
	// consecutivos de una misma sección: el último párrafo del anterior se
	// repite al principio del siguiente, si no pasa de este tamaño.
	OverlapTokens = 80

	// maxSplitLevel es el nivel de encabezado más profundo que abre sección:
	// H1–H3. Los H4–H6 quedan dentro del texto de la sección que los contiene.
	maxSplitLevel = 3
)

// buildChunks divide el documento en Fragmentos: uno por sección H1–H3, más el
// texto previo al primer encabezado. Las secciones sin texto no generan
// Fragmento (su encabezado ya aparece en la ruta de sus subsecciones), salvo
// que el documento se quedara sin ninguno: entonces se conserva el primer
// encabezado para que el documento siga siendo localizable.
func buildChunks(lines []string, fenced []bool, hs []heading) []model.Chunk {
	var splits []heading
	for _, h := range hs {
		if h.level <= maxSplitLevel {
			splits = append(splits, h)
		}
	}

	var chunks []model.Chunk
	emit := func(path []heading, anchor string, from, to int) {
		names := make([]string, len(path))
		for i, h := range path {
			names[i] = h.text
		}
		breadcrumb := strings.Join(names, BreadcrumbSep)
		// Una sección larga da varios Fragmentos con la misma ruta y ancla.
		for _, piece := range splitSection(lines[from:to], fenced[from:to]) {
			chunks = append(chunks, model.Chunk{
				Ord:        len(chunks),
				Breadcrumb: breadcrumb,
				Anchor:     anchor,
				Content:    piece,
				Tokens:     estimateTokens(piece),
			})
		}
	}

	firstSplit := len(lines)
	if len(splits) > 0 {
		firstSplit = splits[0].start
	}
	emit(nil, "", 0, firstSplit)

	var path []heading // encabezados de la ruta actual, de menor a mayor nivel
	for i, h := range splits {
		for len(path) > 0 && path[len(path)-1].level >= h.level {
			path = path[:len(path)-1]
		}
		path = append(path, h)
		to := len(lines)
		if i+1 < len(splits) {
			to = splits[i+1].start
		}
		emit(path, h.anchor, h.end, to)
	}

	if len(chunks) == 0 && len(splits) > 0 {
		chunks = append(chunks, model.Chunk{Breadcrumb: splits[0].text, Anchor: splits[0].anchor})
	}
	return chunks
}

// splitSection devuelve el texto de una sección como uno o varios trozos. Una
// sección que cabe en MaxChunkTokens es un único trozo; una más larga se parte
// por párrafos (un bloque de código cuenta como uno solo) y, si un párrafo o
// bloque ya es demasiado grande por sí solo, por líneas; en ese caso un bloque
// de código puede quedar cortado. Entre trozos consecutivos se repite el último
// párrafo si es pequeño, para no perder el contexto en el corte. Una sección
// vacía no da ningún trozo.
func splitSection(lines []string, fenced []bool) []string {
	body := trimBlankLines(lines)
	if body == "" {
		return nil
	}
	if estimateTokens(body) <= MaxChunkTokens {
		return []string{body}
	}
	var units []string
	for _, p := range paragraphs(lines, fenced) {
		if estimateTokens(p) <= MaxChunkTokens {
			units = append(units, p)
		} else {
			units = append(units, splitByLines(p)...)
		}
	}
	return pack(units)
}

// paragraphs agrupa las líneas en párrafos separados por líneas en blanco. Las
// líneas en blanco dentro de un bloque de código no separan nada.
func paragraphs(lines []string, fenced []bool) []string {
	var out, cur []string
	flush := func() {
		if len(cur) > 0 {
			out = append(out, strings.Join(cur, "\n"))
			cur = nil
		}
	}
	for i, l := range lines {
		if !fenced[i] && strings.TrimSpace(l) == "" {
			flush()
			continue
		}
		cur = append(cur, l)
	}
	flush()
	return out
}

// splitByLines parte un párrafo demasiado grande en trozos de líneas enteras de
// hasta MaxChunkTokens. Una línea que ella sola excede el límite queda entera.
func splitByLines(paragraph string) []string {
	limit := MaxChunkTokens * charsPerToken
	var out, cur []string
	size := 0
	for l := range strings.SplitSeq(paragraph, "\n") {
		n := len([]rune(l)) + 1
		if size+n > limit && len(cur) > 0 {
			out = append(out, strings.Join(cur, "\n"))
			cur, size = nil, 0
		}
		cur = append(cur, l)
		size += n
	}
	return append(out, strings.Join(cur, "\n"))
}

// pack agrupa unidades consecutivas en trozos de hasta MaxChunkTokens. Cada
// trozo, salvo el primero, empieza repitiendo la última unidad del anterior si
// no pasa de OverlapTokens.
func pack(units []string) []string {
	var out []string
	start := 0 // primera unidad del trozo en curso (puede ser el solape)
	fresh := 0 // primera unidad del trozo en curso que no es solape
	tokens := 0
	for i, u := range units {
		t := estimateTokens(u)
		if i > fresh && tokens+t > MaxChunkTokens {
			out = append(out, strings.Join(units[start:i], "\n\n"))
			start, fresh, tokens = i, i, 0
			if prev := estimateTokens(units[i-1]); prev <= OverlapTokens {
				start, tokens = i-1, prev
			}
		}
		tokens += t
	}
	return append(out, strings.Join(units[start:], "\n\n"))
}

// trimBlankLines une las líneas quitando las vacías del principio y del final.
func trimBlankLines(lines []string) string {
	from, to := 0, len(lines)
	for from < to && strings.TrimSpace(lines[from]) == "" {
		from++
	}
	for to > from && strings.TrimSpace(lines[to-1]) == "" {
		to--
	}
	return strings.Join(lines[from:to], "\n")
}

// charsPerToken es la regla habitual para estimar tokens en lenguas latinas.
const charsPerToken = 4

// estimateTokens aproxima el nº de tokens de s a partir de sus caracteres.
func estimateTokens(s string) int {
	return (len([]rune(s)) + charsPerToken - 1) / charsPerToken
}
