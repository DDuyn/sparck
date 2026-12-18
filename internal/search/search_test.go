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

func vec(id int64, v ...float32) model.ChunkVector { return model.ChunkVector{ChunkID: id, Vector: v} }

func ids(scored []Scored) []int64 {
	out := make([]int64, len(scored))
	for i, s := range scored {
		out[i] = s.ChunkID
	}
	return out
}

func TestNearestRanksByCosineSimilarity(t *testing.T) {
	query := []float32{1, 0}
	cands := []model.ChunkVector{
		vec(1, 0, 1),   // ortogonal: coseno 0, fuera
		vec(2, 1, 1),   // 45°: 0,707
		vec(3, 10, 0),  // misma dirección con otra magnitud: coseno 1
		vec(4, -1, 0),  // opuesto: negativo, fuera
		vec(5, 1, 0.1), // casi igual
	}

	got := Nearest(query, cands, 10)

	if want := []int64{3, 5, 2}; !reflect.DeepEqual(ids(got), want) {
		t.Fatalf("orden = %v, want %v", ids(got), want)
	}
	if got[0].Score < 0.999 || got[0].Score > 1.001 {
		t.Errorf("el coseno de vectores paralelos debería ser 1, es %v", got[0].Score)
	}
}

func TestNearestKeepsAtMostKAndBreaksTiesByID(t *testing.T) {
	query := []float32{1, 0}
	cands := []model.ChunkVector{vec(9, 1, 0), vec(3, 2, 0), vec(7, 3, 0), vec(1, 0.5, 0)}

	got := Nearest(query, cands, 2)

	// Los cuatro puntúan 1: se desempata por id.
	if want := []int64{1, 3}; !reflect.DeepEqual(ids(got), want) {
		t.Fatalf("got %v, want %v", ids(got), want)
	}
}

func TestNearestIgnoresVectorsItCannotCompare(t *testing.T) {
	query := []float32{1, 0}
	cands := []model.ChunkVector{
		vec(1, 1, 0, 0), // otra dimensión (otro modelo)
		vec(2, 0, 0),    // vector nulo
		vec(3),          // vacío
		vec(4, 1, 0),    // el único comparable
	}

	if got := Nearest(query, cands, 5); !reflect.DeepEqual(ids(got), []int64{4}) {
		t.Fatalf("got %v, want [4]", ids(got))
	}
	if got := Nearest([]float32{0, 0}, cands, 5); len(got) != 0 {
		t.Errorf("una consulta de vector nulo no se parece a nada: %v", got)
	}
	if got := Nearest(nil, cands, 5); len(got) != 0 {
		t.Errorf("consulta vacía: %v", got)
	}
	if got := Nearest(query, nil, 5); len(got) != 0 {
		t.Errorf("sin candidatos: %v", got)
	}
}

func hitWithChunk(id int64, path string) model.ChunkHit {
	return model.ChunkHit{ChunkID: id, Hit: model.Hit{Source: "s", Path: path}}
}

func chunkIDs(hits []model.ChunkHit) []int64 {
	out := make([]int64, len(hits))
	for i, h := range hits {
		out[i] = h.ChunkID
	}
	return out
}

func TestFuseRanksByReciprocalRankFusion(t *testing.T) {
	text := []model.ChunkHit{hitWithChunk(1, "a"), hitWithChunk(2, "b"), hitWithChunk(3, "c")}
	semantic := []model.ChunkHit{hitWithChunk(3, "c"), hitWithChunk(4, "d"), hitWithChunk(1, "a")}

	got := Fuse(text, semantic)

	// Puntuaciones con k=60:
	//   1: 1/61 + 1/63   = 0,03227 (1º en texto, 3º en semántica)
	//   3: 1/63 + 1/61   = 0,03227 (empata con 1; 1 va antes por aparecer antes)
	//   2: 1/62          = 0,01613 (solo texto, 2º)
	//   4: 1/62          = 0,01613 (solo semántica, 2º; empata con 2, va después)
	if want := []int64{1, 3, 2, 4}; !reflect.DeepEqual(chunkIDs(got), want) {
		t.Fatalf("orden = %v, want %v", chunkIDs(got), want)
	}
	if want := 1.0/61 + 1.0/63; got[0].Hit.Score < want-1e-9 || got[0].Hit.Score > want+1e-9 {
		t.Errorf("score = %v, want %v", got[0].Hit.Score, want)
	}
}

func TestFuseKeepsTheFirstListsHitForAChunkInBothLists(t *testing.T) {
	withSnippet := hitWithChunk(1, "a")
	withSnippet.RawSnippet = "con " + model.MatchStart + "resaltado" + model.MatchEnd
	plain := hitWithChunk(1, "a")
	plain.RawSnippet = "sin resaltar"

	got := Fuse([]model.ChunkHit{withSnippet}, []model.ChunkHit{plain})

	if len(got) != 1 || got[0].RawSnippet != withSnippet.RawSnippet {
		t.Fatalf("got %+v: el Fragmento que está en las dos listas debe conservar el snippet de la primera", got)
	}
}

func TestFuseWithOneEmptyListKeepsTheOtherInOrder(t *testing.T) {
	text := []model.ChunkHit{hitWithChunk(5, "a"), hitWithChunk(6, "b")}

	if got := Fuse(text, nil); !reflect.DeepEqual(chunkIDs(got), []int64{5, 6}) {
		t.Errorf("got %v", chunkIDs(got))
	}
	if got := Fuse(nil, text); !reflect.DeepEqual(chunkIDs(got), []int64{5, 6}) {
		t.Errorf("got %v", chunkIDs(got))
	}
	if got := Fuse(); len(got) != 0 {
		t.Errorf("sin listas: %v", got)
	}
}
