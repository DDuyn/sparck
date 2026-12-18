// Package mdparse extrae de un documento Markdown su frontmatter YAML, su
// título y sus Fragmentos (secciones delimitadas por encabezados). Es puro: no
// toca disco ni base de datos.
package mdparse

import (
	"encoding/json"
	"path"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/DDuyn-ENC/library/internal/model"
)

// Meta es lo que se extrae de un documento.
type Meta struct {
	Title       string
	Frontmatter map[string]any // nunca nil
	Chunks      []model.Chunk
}

// Parse lee el frontmatter, el título y los Fragmentos de content. El título es,
// por orden, el frontmatter `title`, el primer H1 fuera de bloques de código o
// el nombre de fileName sin extensión.
func Parse(content, fileName string) Meta {
	content = strings.TrimPrefix(content, "\uFEFF") // BOM
	fm, body := splitFrontmatter(content)

	lines := splitLines(body)
	fenced := fencedLines(lines)
	hs := scanHeadings(lines, fenced)

	title := ""
	if s, ok := fm["title"].(string); ok {
		title = strings.TrimSpace(s)
	}
	if title == "" {
		for _, h := range hs {
			if h.level == 1 {
				title = h.text
				break
			}
		}
	}
	if title == "" {
		title = strings.TrimSuffix(path.Base(fileName), path.Ext(fileName))
	}
	return Meta{Title: title, Frontmatter: fm, Chunks: buildChunks(lines, fenced, hs)}
}

// splitFrontmatter separa un bloque YAML inicial delimitado por líneas "---".
// Si no hay bloque, o no es YAML válido, devuelve un mapa vacío y el texto
// completo. Un bloque vacío ("---" y "---" seguidas) se quita igualmente.
func splitFrontmatter(content string) (map[string]any, string) {
	empty := map[string]any{}
	lines := strings.Split(content, "\n")
	if len(lines) == 0 || strings.TrimRight(lines[0], " \t\r") != "---" {
		return empty, content
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimRight(lines[i], " \t\r") != "---" {
			continue
		}
		var fm map[string]any
		raw := strings.Join(lines[1:i], "\n")
		if err := yaml.Unmarshal([]byte(raw), &fm); err != nil {
			return empty, content
		}
		if fm == nil {
			fm = empty
		}
		if _, err := json.Marshal(fm); err != nil { // claves no textuales, etc.
			return empty, content
		}
		return fm, strings.Join(lines[i+1:], "\n")
	}
	return empty, content
}
