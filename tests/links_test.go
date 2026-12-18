package tests

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/DDuyn-ENC/library/internal/library"
)

// backlinks devuelve las rutas de los Documentos que enlazan a source:path.
func backlinks(t *testing.T, lib *library.Library, source, path string) []string {
	t.Helper()
	d, err := lib.Doc(context.Background(), source, path)
	if err != nil {
		t.Fatalf("Doc(%s, %s): %v", source, path, err)
	}
	var out []string
	for _, b := range d.Backlinks {
		out = append(out, b.Path)
	}
	return out
}

func TestADocumentListsTheDocumentsThatLinkToIt(t *testing.T) {
	lib := openFixture(t, "links")

	cases := map[string][]string{
		"b.md":     {"a.md", "sub/c.md"}, // a.md lo enlaza dos veces: cuenta una; d.md solo lo usa en imagen y código
		"a.md":     {"b.md", "sub/c.md"}, // ../a.md#frag desde sub/ se resuelve a a.md
		"sub/c.md": nil,
		"d.md":     nil,
	}
	for path, want := range cases {
		if got := backlinks(t, lib, "links", path); !reflect.DeepEqual(got, want) {
			t.Errorf("backlinks of %s = %v, want %v", path, got, want)
		}
	}
}

func TestBacklinksCarryTheTitleAndTypeOfTheLinkingDocument(t *testing.T) {
	lib := openFixture(t, "links")

	d, _ := lib.Doc(context.Background(), "links", "b.md")

	want := library.DocRef{Source: "links", Path: "a.md", Type: "doc", Title: "A"}
	if len(d.Backlinks) == 0 || d.Backlinks[0] != want {
		t.Errorf("Backlinks[0] = %+v, want %+v", d.Backlinks, want)
	}
}

func TestLinksAreUpdatedWhenADocumentChangesOrDisappears(t *testing.T) {
	lib, dir := tempLibrary(t)
	writeFile(t, dir, "a.md", "# A\n\n[b](b.md)")
	writeFile(t, dir, "b.md", "# B\n\ntexto")
	mustIndex(t, lib)
	if got := backlinks(t, lib, "s", "b.md"); !reflect.DeepEqual(got, []string{"a.md"}) {
		t.Fatalf("inicial: %v", got)
	}

	// a.md deja de enlazar a b.md y enlaza a c.md.
	writeFile(t, dir, "a.md", "# A\n\n[c](c.md)")
	writeFile(t, dir, "c.md", "# C\n\ntexto")
	mustIndex(t, lib)
	if got := backlinks(t, lib, "s", "b.md"); got != nil {
		t.Errorf("after removing the link, b.md still has backlinks: %v", got)
	}
	if got := backlinks(t, lib, "s", "c.md"); !reflect.DeepEqual(got, []string{"a.md"}) {
		t.Errorf("after adding the link: %v", got)
	}

	// a.md se borra: sus enlaces desaparecen con él.
	if err := os.Remove(filepath.Join(dir, "a.md")); err != nil {
		t.Fatal(err)
	}
	mustIndex(t, lib)
	if got := backlinks(t, lib, "s", "c.md"); got != nil {
		t.Errorf("after deleting a.md, c.md still has backlinks: %v", got)
	}
}

func TestALinkToADocumentThatAppearsLaterCountsOnceItExists(t *testing.T) {
	lib, dir := tempLibrary(t)
	writeFile(t, dir, "a.md", "# A\n\n[futuro](later.md)")
	mustIndex(t, lib)

	writeFile(t, dir, "later.md", "# Later\n\ntexto")
	mustIndex(t, lib)

	if got := backlinks(t, lib, "s", "later.md"); !reflect.DeepEqual(got, []string{"a.md"}) {
		t.Errorf("backlinks = %v, want [a.md]: indexing order must not matter", got)
	}
}

func TestLinksStayInsideTheirOwnSource(t *testing.T) {
	one, two := t.TempDir(), t.TempDir()
	writeFile(t, one, "a.md", "# A\n\n[b](b.md)")
	writeFile(t, two, "b.md", "# B (en la otra Fuente)\n\ntexto")
	lib, err := library.Open(library.Config{
		Index:   library.IndexConfig{Path: filepath.Join(t.TempDir(), "i.db")},
		Sources: []library.SourceConfig{{Name: "one", Path: one}, {Name: "two", Path: two}},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	mustIndex(t, lib)

	if got := backlinks(t, lib, "two", "b.md"); got != nil {
		t.Errorf("a relative link does not cross sources: %v", got)
	}
}

func TestExistingIndexesAreRelinkedOnTheNextIndex(t *testing.T) {
	// Un Documento que cambia de contenido reemplaza sus enlaces, no los acumula.
	lib, dir := tempLibrary(t)
	writeFile(t, dir, "a.md", "# A\n\n[b](b.md) [c](c.md)")
	writeFile(t, dir, "c.md", "# C\n\ntexto")
	mustIndex(t, lib)
	if got := backlinks(t, lib, "s", "c.md"); !reflect.DeepEqual(got, []string{"a.md"}) {
		t.Fatalf("inicial: %v", got)
	}
	writeFile(t, dir, "a.md", "# A\n\n[b](b.md)")
	mustIndex(t, lib)

	if got := backlinks(t, lib, "s", "c.md"); got != nil {
		t.Errorf("c.md keeps a link that no longer exists: %v", got)
	}
}
