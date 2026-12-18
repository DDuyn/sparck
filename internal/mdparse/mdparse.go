// Package mdparse extrae metadatos de un documento Markdown: frontmatter YAML
// y título. Es puro: no toca disco ni base de datos.
package mdparse

import (
	"encoding/json"
	"path"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// Meta son los metadatos de un documento.
type Meta struct {
	Title       string
	Frontmatter map[string]any // nunca nil
}

var (
	h1    = regexp.MustCompile(`^#[ \t]+(.+?)(?:[ \t]+#+)?[ \t]*$`)
	fence = regexp.MustCompile("^[ ]{0,3}(```|~~~)")
)

// Parse lee el frontmatter y el título de content. El título es, por orden,
// el frontmatter `title`, el primer H1 fuera de bloques de código o el nombre
// de fileName sin extensión.
func Parse(content, fileName string) Meta {
	content = strings.TrimPrefix(content, "\uFEFF") // BOM
	fm, body := splitFrontmatter(content)

	title := ""
	if s, ok := fm["title"].(string); ok {
		title = strings.TrimSpace(s)
	}
	if title == "" {
		title = firstH1(body)
	}
	if title == "" {
		title = strings.TrimSuffix(path.Base(fileName), path.Ext(fileName))
	}
	return Meta{Title: title, Frontmatter: fm}
}

// splitFrontmatter separa un bloque YAML inicial delimitado por líneas "---".
// Si no hay bloque, o no es YAML válido, devuelve un mapa vacío y el texto
// completo.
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
		if err := yaml.Unmarshal([]byte(raw), &fm); err != nil || fm == nil {
			return empty, content
		}
		if _, err := json.Marshal(fm); err != nil { // claves no textuales, etc.
			return empty, content
		}
		return fm, strings.Join(lines[i+1:], "\n")
	}
	return empty, content
}

func firstH1(body string) string {
	inFence := false
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimRight(line, "\r")
		if fence.MatchString(line) {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if m := h1.FindStringSubmatch(line); m != nil {
			return strings.TrimSpace(m[1])
		}
	}
	return ""
}
