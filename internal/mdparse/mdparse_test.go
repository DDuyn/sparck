package mdparse

import "testing"

func TestParseTitle(t *testing.T) {
	cases := []struct {
		name, content, file, want string
	}{
		{"primer H1", "# Hola\n\ntexto", "a.md", "Hola"},
		{"H1 con cierre ATX", "# Hola ##\n", "a.md", "Hola"},
		{"ignora H2", "## Sub\n\n# Real\n", "a.md", "Real"},
		{"H1 dentro de bloque ```", "```\n# no\n```\n# Sí\n", "a.md", "Sí"},
		{"H1 dentro de bloque ~~~", "~~~\n# no\n~~~\n# Sí\n", "a.md", "Sí"},
		{"sin título: nombre del archivo", "solo texto", "notas-previas.md", "notas-previas"},
		{"nombre con ruta", "solo texto", "a/b/SKILL.md", "SKILL"},
		{"frontmatter gana al H1", "---\ntitle: Del frontmatter\n---\n# Del H1\n", "a.md", "Del frontmatter"},
		{"frontmatter sin title: H1", "---\nstatus: x\n---\n# Del H1\n", "a.md", "Del H1"},
		{"title vacío: H1", "---\ntitle: \"  \"\n---\n# Del H1\n", "a.md", "Del H1"},
		{"con BOM", "\uFEFF# Con BOM\n", "a.md", "Con BOM"},
		{"BOM y frontmatter", "\uFEFF---\ntitle: T\n---\n", "a.md", "T"},
		{"CRLF", "---\r\ntitle: Crlf\r\n---\r\n# H\r\n", "a.md", "Crlf"},
		{"H1 tras frontmatter con CRLF", "---\r\nx: 1\r\n---\r\n# Título\r\n", "a.md", "Título"},
		{"hash sin espacio no es H1", "#nope\n", "a.md", "a"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Parse(tc.content, tc.file).Title; got != tc.want {
				t.Errorf("title = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParseFrontmatter(t *testing.T) {
	cases := []struct {
		name, content string
		wantKeys      int
	}{
		{"sin frontmatter", "# H\n", 0},
		{"válido", "---\na: 1\nb: [x, y]\n---\n# H\n", 2},
		{"sin cierre: texto normal", "---\na: 1\n# H\n", 0},
		{"YAML roto: texto normal", "---\na: [\n---\n# H\n", 0},
		{"vacío", "---\n---\n# H\n", 0},
		{"--- no al principio", "# H\n---\na: 1\n---\n", 0},
		{"claves numéricas pasan a texto", "---\n1: uno\n---\n", 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fm := Parse(tc.content, "a.md").Frontmatter
			if fm == nil {
				t.Fatal("Frontmatter nunca debe ser nil")
			}
			if len(fm) != tc.wantKeys {
				t.Errorf("keys = %v, want %d", fm, tc.wantKeys)
			}
		})
	}
}

func TestParseBrokenFrontmatterKeepsTitleFromBody(t *testing.T) {
	if got := Parse("---\na: [\n---\n# Cuerpo\n", "a.md").Title; got != "Cuerpo" {
		t.Errorf("title = %q, want Cuerpo", got)
	}
}
