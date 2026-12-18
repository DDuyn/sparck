package search

import (
	"reflect"
	"testing"

	"github.com/DDuyn-ENC/library/internal/model"
)

func chunkHit(source, path, breadcrumb string, score float64) model.ChunkHit {
	return model.ChunkHit{Hit: model.Hit{Source: source, Path: path, Breadcrumb: breadcrumb, Score: score}}
}

func TestGroupByDocumentKeepsTheBestChunkOfEachDocumentInRankOrder(t *testing.T) {
	// Entrada ordenada de mejor a peor, como la devuelve el índice.
	in := []model.ChunkHit{
		chunkHit("s", "a.md", "A1", 9),
		chunkHit("s", "b.md", "B1", 8),
		chunkHit("s", "a.md", "A2", 7), // segundo Fragmento de a.md: se descarta
		chunkHit("t", "a.md", "TA", 6), // misma ruta en otra Fuente: otro Documento
	}

	got := GroupByDocument(in)

	type row struct{ source, path, breadcrumb string }
	var rows []row
	for _, h := range got {
		rows = append(rows, row{h.Source, h.Path, h.Breadcrumb})
	}
	want := []row{{"s", "a.md", "A1"}, {"s", "b.md", "B1"}, {"t", "a.md", "TA"}}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("got %v, want %v", rows, want)
	}
}

func TestGroupByDocumentWithoutHitsReturnsNothing(t *testing.T) {
	if got := GroupByDocument(nil); len(got) != 0 {
		t.Fatalf("got %v, want vacío", got)
	}
}

func TestGroupByDocumentParsesTheSnippetOfTheKeptChunk(t *testing.T) {
	in := []model.ChunkHit{{
		Hit:        model.Hit{Source: "s", Path: "a.md"},
		RawSnippet: "dice " + model.MatchStart + "hola" + model.MatchEnd,
	}}

	got := GroupByDocument(in)

	want := []model.Span{{Text: "dice "}, {Text: "hola", Match: true}}
	if !reflect.DeepEqual(got[0].Snippet, want) {
		t.Fatalf("snippet = %v, want %v", got[0].Snippet, want)
	}
}

func TestParseSnippet(t *testing.T) {
	s, e := model.MatchStart, model.MatchEnd
	cases := []struct {
		name string
		raw  string
		want []model.Span
	}{
		{"vacío", "", nil},
		{"sin coincidencias", "solo contexto", []model.Span{{Text: "solo contexto"}}},
		{"una coincidencia", "a " + s + "b" + e + " c", []model.Span{{Text: "a "}, {Text: "b", Match: true}, {Text: " c"}}},
		{"coincidencia al inicio", s + "b" + e + " c", []model.Span{{Text: "b", Match: true}, {Text: " c"}}},
		{"coincidencia al final", "a " + s + "b" + e, []model.Span{{Text: "a "}, {Text: "b", Match: true}}},
		{"varias", s + "a" + e + " y " + s + "b" + e, []model.Span{{Text: "a", Match: true}, {Text: " y "}, {Text: "b", Match: true}}},
		{"sin cierre: lo que queda es coincidencia", "a " + s + "b", []model.Span{{Text: "a "}, {Text: "b", Match: true}}},
		{"marca de cierre suelta se ignora", "a" + e + "b", []model.Span{{Text: "ab"}}},
		{"solo un cierre suelto: sin tramos", e, nil},
		{"con elipsis", "…" + s + "x" + e + "…", []model.Span{{Text: "…"}, {Text: "x", Match: true}, {Text: "…"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ParseSnippet(tc.raw); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("ParseSnippet(%q) = %v, want %v", tc.raw, got, tc.want)
			}
		})
	}
}
