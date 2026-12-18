package mdparse

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

type wantChunk struct{ breadcrumb, anchor, content string }

func chunksOf(content string) []wantChunk {
	var out []wantChunk
	for _, c := range Parse(content, "doc.md").Chunks {
		out = append(out, wantChunk{c.Breadcrumb, c.Anchor, c.Content})
	}
	return out
}

func TestChunkSplitting(t *testing.T) {
	cases := []struct {
		name, doc string
		want      []wantChunk
	}{
		{
			"sin contenido: sin Fragmentos",
			"", nil,
		},
		{
			"solo espacios: sin Fragmentos",
			"\n\n  \n", nil,
		},
		{
			"sin encabezados: un Fragmento sin ruta ni ancla",
			"solo texto\n\notro párrafo",
			[]wantChunk{{"", "", "solo texto\n\notro párrafo"}},
		},
		{
			"anidamiento H1 > H2 > H3 y vuelta a H2",
			"# A\n\ntexto a\n\n## B\n\ntexto b\n\n### C\n\ntexto c\n\n## D\n\ntexto d\n",
			[]wantChunk{
				{"A", "a", "texto a"},
				{"A › B", "b", "texto b"},
				{"A › B › C", "c", "texto c"},
				{"A › D", "d", "texto d"},
			},
		},
		{
			"texto previo al primer encabezado",
			"intro\n\n# A\n\ntexto",
			[]wantChunk{{"", "", "intro"}, {"A", "a", "texto"}},
		},
		{
			"un H4 no abre sección: queda en el texto",
			"# A\n\n#### Detalle\n\nmás texto\n",
			[]wantChunk{{"A", "a", "#### Detalle\n\nmás texto"}},
		},
		{
			"saltar de nivel (H1 a H3) no deja huecos en la ruta",
			"# A\n\n### C\n\ntexto",
			[]wantChunk{{"A › C", "c", "texto"}},
		},
		{
			"volver a un nivel superior cierra los inferiores",
			"## B\n\ntb\n\n# A\n\nta",
			[]wantChunk{{"B", "b", "tb"}, {"A", "a", "ta"}},
		},
		{
			"las secciones sin texto no generan Fragmento",
			"# A\n\n## B\n\ntexto b\n",
			[]wantChunk{{"A › B", "b", "texto b"}},
		},
		{
			"un documento solo de encabezados conserva el primero",
			"# Solo título\n\n## Sub\n",
			[]wantChunk{{"Solo título", "solo-título", ""}},
		},
		{
			"# dentro de una valla ``` no es encabezado",
			"# A\n\n```bash\n# comentario\necho\n```\n\nfin",
			[]wantChunk{{"A", "a", "```bash\n# comentario\necho\n```\n\nfin"}},
		},
		{
			"# dentro de una valla ~~~ no es encabezado",
			"# A\n\n~~~\n# no\n~~~\n",
			[]wantChunk{{"A", "a", "~~~\n# no\n~~~"}},
		},
		{
			"una valla no se cierra con otro tipo de valla",
			"# A\n\n```\n~~~\n# sigue dentro\n```\n\n## B\n\ntb",
			[]wantChunk{{"A", "a", "```\n~~~\n# sigue dentro\n```"}, {"A › B", "b", "tb"}},
		},
		{
			"una valla larga no se cierra con una más corta",
			"# A\n\n````\n```\n# dentro\n```\n````\n\n## B\n\ntb",
			[]wantChunk{{"A", "a", "````\n```\n# dentro\n```\n````"}, {"A › B", "b", "tb"}},
		},
		{
			"una valla sin cerrar llega hasta el final",
			"# A\n\n```\n# nunca se cierra\n## ni esto",
			[]wantChunk{{"A", "a", "```\n# nunca se cierra\n## ni esto"}},
		},
		{
			"el frontmatter no es contenido",
			"---\ntitle: T\n---\n\n# A\n\ntexto",
			[]wantChunk{{"A", "a", "texto"}},
		},
		{
			"un frontmatter vacío tampoco",
			"---\n---\n# A\n\ntexto",
			[]wantChunk{{"A", "a", "texto"}},
		},
		{
			"finales de línea CRLF",
			"# A\r\n\r\ntexto\r\n\r\n## B\r\n\r\ntb\r\n",
			[]wantChunk{{"A", "a", "texto"}, {"A › B", "b", "tb"}},
		},
		{
			"encabezado con cierre ATX y sin espacio tras #",
			"# A ##\n\ntexto\n\n#no-es-encabezado\n",
			[]wantChunk{{"A", "a", "texto\n\n#no-es-encabezado"}},
		},
		{
			"sangría de hasta tres espacios sigue siendo encabezado; cuatro es código",
			"   # A\n\ntexto\n\n    # código\n",
			[]wantChunk{{"A", "a", "texto\n\n    # código"}},
		},
		{
			"la ruta usa el texto plano del encabezado",
			"## `Open` y **Close** de [la API](http://x.y)\n\ntexto",
			[]wantChunk{{"Open y Close de la API", "open-y-close-de-la-api", "texto"}},
		},
		{
			"anclas únicas: se numera sobre todos los niveles",
			"# A\n\n#### Uso\n\nx\n\n## Uso\n\ny\n\n## Uso\n\nz",
			[]wantChunk{
				{"A", "a", "#### Uso\n\nx"},
				{"A › Uso", "uso-1", "y"},
				{"A › Uso", "uso-2", "z"},
			},
		},
		{
			"ancla: conserva letras Unicode, quita puntuación",
			"## I. Introducción & Alcance (v2)\n\nt",
			[]wantChunk{{"I. Introducción & Alcance (v2)", "i-introducción--alcance-v2", "t"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := chunksOf(tc.doc)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("\ngot  %q\nwant %q", got, tc.want)
			}
		})
	}
}

func TestChunkOrdAndTokensAreFilledIn(t *testing.T) {
	chunks := Parse("# A\n\n"+strings.Repeat("a", 40)+"\n\n## B\n\nbb\n", "doc.md").Chunks

	if len(chunks) != 2 {
		t.Fatalf("got %d Fragmentos, want 2", len(chunks))
	}
	for i, c := range chunks {
		if c.Ord != i {
			t.Errorf("chunk %d: Ord = %d", i, c.Ord)
		}
	}
	if chunks[0].Tokens != 10 { // 40 caracteres / 4
		t.Errorf("Tokens = %d, want 10", chunks[0].Tokens)
	}
}

func TestSetextHeadingsOpenSections(t *testing.T) {
	cases := []struct {
		name, doc string
		want      []wantChunk
	}{
		{
			"H1 con === y H2 con ---",
			"Título\n======\n\ntexto\n\nSubtítulo\n---------\n\nsub texto\n",
			[]wantChunk{{"Título", "título", "texto"}, {"Título › Subtítulo", "subtítulo", "sub texto"}},
		},
		{
			"un --- tras una línea en blanco es una regla horizontal",
			"# A\n\ntexto\n\n---\n\nmás texto\n",
			[]wantChunk{{"A", "a", "texto\n\n---\n\nmás texto"}},
		},
		{
			"el subrayado de una tabla no es encabezado",
			"# A\n\n| a | b |\n|---|---|\n| 1 | 2 |\n",
			[]wantChunk{{"A", "a", "| a | b |\n|---|---|\n| 1 | 2 |"}},
		},
		{
			"una lista seguida de --- no es encabezado",
			"# A\n\n- uno\n---\n",
			[]wantChunk{{"A", "a", "- uno\n---"}},
		},
		{
			"dentro de una valla no cuenta",
			"# A\n\n```\ntexto\n=====\n```\n",
			[]wantChunk{{"A", "a", "```\ntexto\n=====\n```"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := chunksOf(tc.doc); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("\ngot  %q\nwant %q", got, tc.want)
			}
		})
	}
}

func TestSetextH1GivesTheTitle(t *testing.T) {
	if got := Parse("Mi título\n=========\n\ntexto", "x.md").Title; got != "Mi título" {
		t.Errorf("title = %q, want %q", got, "Mi título")
	}
}

// numberedParagraphs devuelve n párrafos numerados (P00, P01…) de 4+8*words caracteres.
func numberedParagraphs(n, words int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("P%02d ", i) + strings.Repeat("palabra ", words)
	}
	return out
}

// indexesIn devuelve qué párrafos de ps contiene content, en orden.
func indexesIn(content string, ps []string) []int {
	var out []int
	for i, p := range ps {
		if strings.Contains(content, p) {
			out = append(out, i)
		}
	}
	return out
}

func TestLongSectionsAreSplitByParagraphsWithOverlap(t *testing.T) {
	ps := numberedParagraphs(40, 29) // 40 párrafos de ~60 tokens: ~2400 tokens
	doc := "# Largo\n\n" + strings.Join(ps, "\n\n")

	chunks := Parse(doc, "doc.md").Chunks

	if len(chunks) < 3 {
		t.Fatalf("got %d Fragmentos, want al menos 3 para ~2400 tokens", len(chunks))
	}
	prevLast := -1
	for i, c := range chunks {
		if c.Breadcrumb != "Largo" || c.Anchor != "largo" || c.Ord != i {
			t.Errorf("chunk %d: breadcrumb=%q anchor=%q ord=%d", i, c.Breadcrumb, c.Anchor, c.Ord)
		}
		if limit := MaxChunkTokens + OverlapTokens; c.Tokens > limit {
			t.Errorf("chunk %d: %d tokens, máximo %d", i, c.Tokens, limit)
		}
		idx := indexesIn(c.Content, ps)
		if len(idx) == 0 {
			t.Fatalf("chunk %d no contiene ningún párrafo entero", i)
		}
		if i == 0 && idx[0] != 0 {
			t.Errorf("el primer Fragmento empieza en el párrafo %d, no en el 0", idx[0])
		}
		if i > 0 && idx[0] != prevLast {
			t.Errorf("chunk %d empieza en el párrafo %d; el anterior acabó en %d (el solape es el último párrafo)", i, idx[0], prevLast)
		}
		prevLast = idx[len(idx)-1]
	}
	if prevLast != len(ps)-1 {
		t.Errorf("el último Fragmento acaba en el párrafo %d, no en el %d", prevLast, len(ps)-1)
	}
}

func TestParagraphsTooBigToOverlapStartTheNextChunkClean(t *testing.T) {
	ps := numberedParagraphs(20, 49) // ~100 tokens por párrafo: más que OverlapTokens
	doc := "# Largo\n\n" + strings.Join(ps, "\n\n")

	chunks := Parse(doc, "doc.md").Chunks

	if len(chunks) < 3 {
		t.Fatalf("got %d Fragmentos, want al menos 3", len(chunks))
	}
	for i := 1; i < len(chunks); i++ {
		prev, cur := indexesIn(chunks[i-1].Content, ps), indexesIn(chunks[i].Content, ps)
		if cur[0] != prev[len(prev)-1]+1 {
			t.Errorf("chunk %d empieza en %d, tras acabar el anterior en %d: sin solape debería ser el siguiente", i, cur[0], prev[len(prev)-1])
		}
	}
}
func TestShortSectionsAreNeverSplit(t *testing.T) {
	doc := "# A\n\n" + strings.Join(numberedParagraphs(7, 49), "\n\n") // ~700 tokens
	if n := len(Parse(doc, "doc.md").Chunks); n != 1 {
		t.Fatalf("got %d Fragmentos, want 1", n)
	}
}

func TestAnOversizedParagraphIsSplitByLines(t *testing.T) {
	var lines []string
	for i := 0; i < 300; i++ {
		lines = append(lines, fmt.Sprintf("línea %03d "+strings.Repeat("x", 30), i)) // ~40 caracteres
	}
	doc := "# A\n\n" + strings.Join(lines, "\n") // un solo párrafo de ~3000 tokens

	chunks := Parse(doc, "doc.md").Chunks

	if len(chunks) < 3 {
		t.Fatalf("got %d Fragmentos, want al menos 3", len(chunks))
	}
	for i, c := range chunks {
		if c.Tokens > MaxChunkTokens+OverlapTokens {
			t.Errorf("chunk %d: %d tokens", i, c.Tokens)
		}
	}
	for _, want := range []string{"línea 000", "línea 150", "línea 299"} {
		found := false
		for _, c := range chunks {
			found = found || strings.Contains(c.Content, want)
		}
		if !found {
			t.Errorf("se perdió %q", want)
		}
	}
}

func TestAFencedBlockWithBlankLinesStaysInOnePiece(t *testing.T) {
	code := "```go\n" + strings.Repeat("x := 1\n\n", 40) + "```" // ~100 tokens con líneas en blanco dentro
	doc := "# A\n\n" + strings.Join(numberedParagraphs(8, 49), "\n\n") + "\n\n" + code

	chunks := Parse(doc, "doc.md").Chunks

	for i, c := range chunks {
		if strings.Count(c.Content, "```")%2 != 0 {
			t.Errorf("chunk %d parte el bloque de código por la mitad:\n%.80s…", i, c.Content)
		}
	}
}
