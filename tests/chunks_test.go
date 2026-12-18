package tests

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DDuyn-ENC/library"
)

// openChunks abre e indexa testdata/chunks.
func openChunks(t *testing.T) *library.Library {
	t.Helper()
	src, _ := filepath.Abs(filepath.Join("testdata", "chunks"))
	lib, err := library.Open(library.Config{
		Index:   library.IndexConfig{Path: filepath.Join(t.TempDir(), "i.db")},
		Sources: []library.SourceConfig{{Name: "kit", Path: src}},
	})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { lib.Close() })
	mustIndex(t, lib)
	return lib
}

// searchDoc busca q y exige un único resultado para el Documento path.
func searchDoc(t *testing.T, lib *library.Library, q, path string) library.Result {
	t.Helper()
	res, err := lib.Search(context.Background(), q)
	if err != nil {
		t.Fatalf("Search(%q): %v", q, err)
	}
	var found []library.Result
	for _, r := range res {
		if r.Path == path {
			found = append(found, r)
		}
	}
	if len(found) != 1 {
		t.Fatalf("Search(%q): %d resultados para %s (total %d), want exactamente 1", q, len(found), path, len(res))
	}
	return found[0]
}

func TestSearchPointsToTheSectionContainingTheMatch(t *testing.T) {
	lib := openChunks(t)

	cases := []struct {
		query, breadcrumb, anchor string
	}{
		{"topacio", "Constitución › Principios › I. Biblioteca primero", "i-biblioteca-primero"},
		{"opalo", "Constitución › Principios › II. Texto plano", "ii-texto-plano"},
		{"jade", "Constitución › Gobierno", "gobierno"},
		{"general", "Constitución", "constitución"},
		{"cuarzo", "", ""}, // el texto previo al primer encabezado es su propio Fragmento
	}
	for _, tc := range cases {
		t.Run(tc.query, func(t *testing.T) {
			r := searchDoc(t, lib, tc.query, "constitution.md")
			if r.Breadcrumb != tc.breadcrumb || r.Anchor != tc.anchor {
				t.Errorf("breadcrumb=%q anchor=%q, want %q %q", r.Breadcrumb, r.Anchor, tc.breadcrumb, tc.anchor)
			}
		})
	}
}

func TestHashLinesInsideCodeBlocksAndDeepHeadingsDoNotStartNewSections(t *testing.T) {
	lib := openChunks(t)

	// "comentario" está en un bloque de código; "ámbar" bajo un H4; "berilo" tras el código.
	// Los tres viven en la sección "Gobierno".
	for _, q := range []string{"comentario", "ambar", "berilo"} {
		r := searchDoc(t, lib, q, "constitution.md")
		if r.Breadcrumb != "Constitución › Gobierno" || r.Anchor != "gobierno" {
			t.Errorf("%q: breadcrumb=%q anchor=%q, want la sección Gobierno", q, r.Breadcrumb, r.Anchor)
		}
	}
}

func TestEachDocumentAppearsOnceEvenIfManySectionsMatch(t *testing.T) {
	lib := openChunks(t)

	// "palabra" aparece en cuatro secciones de constitution.md: un solo resultado.
	searchDoc(t, lib, "palabra", "constitution.md")
}

func TestTheBestSectionOfTheDocumentRepresentsIt(t *testing.T) {
	lib := openChunks(t)

	r := searchDoc(t, lib, "turmalina", "ranking.md")

	if r.Breadcrumb != "Ranking › Sección dedicada" || r.Anchor != "sección-dedicada" {
		t.Errorf("breadcrumb=%q anchor=%q, want la sección donde aparece más veces", r.Breadcrumb, r.Anchor)
	}
}

func TestSnippetHighlightsTheMatchedTerms(t *testing.T) {
	lib := openChunks(t)

	r := searchDoc(t, lib, "opalo", "constitution.md") // sin tilde: debe resaltar "ópalo"

	var matches []string
	var text strings.Builder
	for _, s := range r.Snippet {
		text.WriteString(s.Text)
		if s.Match {
			matches = append(matches, s.Text)
		}
	}
	if len(matches) != 1 || matches[0] != "ópalo" {
		t.Errorf("coincidencias resaltadas = %v, want [ópalo]", matches)
	}
	if !strings.Contains(text.String(), "Se prefiere el formato texto") {
		t.Errorf("el snippet debería incluir contexto: %q", text.String())
	}
}

func TestAMatchOnlyInAHeadingStillFindsTheDocument(t *testing.T) {
	lib := openChunks(t)

	// "Principios" solo aparece en encabezados, nunca en el cuerpo.
	r := searchDoc(t, lib, "principios", "constitution.md")

	if !strings.Contains(r.Breadcrumb, "Principios") {
		t.Errorf("breadcrumb = %q, debería pasar por Principios", r.Breadcrumb)
	}
}

func TestReindexingDropsSectionsThatNoLongerExist(t *testing.T) {
	lib, dir := tempLibrary(t)
	ctx := context.Background()
	writeFile(t, dir, "a.md", "# A\n\n## Uno\n\nmanzana\n\n## Dos\n\npera\n")
	mustIndex(t, lib)

	writeFile(t, dir, "a.md", "# A\n\n## Uno\n\nmanzana\n")
	mustIndex(t, lib)

	if got, _ := lib.Search(ctx, "pera"); len(got) != 0 {
		t.Errorf("la sección eliminada sigue buscable: %v", paths(got))
	}
	if got, _ := lib.Search(ctx, "manzana"); len(got) != 1 {
		t.Errorf("la sección que queda se perdió: %v", paths(got))
	}
}

func TestEverySectionOfALongSectionIsSearchableUnderTheSameHeading(t *testing.T) {
	lib, dir := tempLibrary(t)
	var doc strings.Builder
	doc.WriteString("# Largo\n\nalfa inicio de la sección.\n\n")
	for i := 0; i < 40; i++ {
		doc.WriteString(strings.Repeat("relleno ", 40) + "\n\n") // ~320 caracteres por párrafo
	}
	doc.WriteString("omega final de la sección.\n")
	writeFile(t, dir, "largo.md", doc.String())
	mustIndex(t, lib)

	for _, q := range []string{"alfa", "omega"} {
		r := searchDoc(t, lib, q, "largo.md")
		if r.Breadcrumb != "Largo" || r.Anchor != "largo" {
			t.Errorf("%s: breadcrumb=%q anchor=%q, want Largo/largo", q, r.Breadcrumb, r.Anchor)
		}
	}
}
