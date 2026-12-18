package tests

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/DDuyn-ENC/library"
)

func TestOnlyMarkdownOutsideExcludedFoldersIsIndexed(t *testing.T) {
	lib := openBasic(t)
	ctx := context.Background()
	if _, err := lib.Index(ctx); err != nil {
		t.Fatal(err)
	}

	got, err := lib.Search(ctx, "configuración")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"basic:constitution.md",
		"basic:docs/guide.md",
	}
	g := paths(got)
	if len(g) != len(want) || g[0] != want[0] || g[1] != want[1] {
		t.Fatalf("results = %v, want %v (no node_modules nor .txt)", g, want)
	}
}

func TestSourceExcludeAddsToDefaultsInsteadOfReplacingThem(t *testing.T) {
	src, _ := filepath.Abs(filepath.Join("testdata", "basic"))
	lib, err := library.Open(library.Config{
		Index: library.IndexConfig{Path: filepath.Join(t.TempDir(), "i.db")},
		Sources: []library.SourceConfig{{
			Name: "basic", Path: src, Exclude: []string{"**/docs/**"},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	ctx := context.Background()
	if _, err := lib.Index(ctx); err != nil {
		t.Fatal(err)
	}

	got, _ := lib.Search(ctx, "configuración")
	if g := paths(got); len(g) != 1 || g[0] != "basic:constitution.md" {
		t.Fatalf("results = %v, want only constitution.md (docs excluded by the user, node_modules by default)", g)
	}
}

func TestReindexingChangedDocumentReplacesItsContent(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "a.md")
	write := func(s string) {
		if err := os.WriteFile(doc, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	lib, err := library.Open(library.Config{
		Index:   library.IndexConfig{Path: filepath.Join(t.TempDir(), "i.db")},
		Sources: []library.SourceConfig{{Name: "s", Path: dir}},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	ctx := context.Background()

	write("# A\n\nmanzana")
	if _, err := lib.Index(ctx); err != nil {
		t.Fatal(err)
	}
	write("# A\n\npera")
	if _, err := lib.Index(ctx); err != nil {
		t.Fatal(err)
	}

	if got, _ := lib.Search(ctx, "manzana"); len(got) != 0 {
		t.Errorf("contenido antiguo sigue buscable: %v", paths(got))
	}
	if got, _ := lib.Search(ctx, "pera"); len(got) != 1 {
		t.Errorf("new content not found: %v", paths(got))
	}
}

func TestReopeningExistingIndexKeepsDocumentsAndMigrationsAreIdempotent(t *testing.T) {
	src, _ := filepath.Abs(filepath.Join("testdata", "basic"))
	cfg := library.Config{
		Index:   library.IndexConfig{Path: filepath.Join(t.TempDir(), "i.db")},
		Sources: []library.SourceConfig{{Name: "basic", Path: src}},
	}
	ctx := context.Background()

	first, err := library.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.Index(ctx); err != nil {
		t.Fatal(err)
	}
	first.Close()

	second, err := library.Open(cfg)
	if err != nil {
		t.Fatalf("reopening an existing index: %v", err)
	}
	defer second.Close()
	if got, _ := second.Search(ctx, "contraseña"); len(got) != 1 {
		t.Fatalf("after reopening, results = %v, want 1", paths(got))
	}
}

func TestIndexReportsAddedModifiedDeletedAndUnchanged(t *testing.T) {
	lib, dir := tempLibrary(t)
	writeFile(t, dir, "a.md", "# A\n\nmanzana")
	writeFile(t, dir, "b.md", "# B\n\npera")

	rep := mustIndex(t, lib)
	if rep.Added != 2 || rep.Modified != 0 || rep.Deleted != 0 || rep.Unchanged != 0 {
		t.Fatalf("first run = %+v, want 2 added", rep)
	}

	rep = mustIndex(t, lib)
	if rep.Unchanged != 2 || rep.Added != 0 || rep.Modified != 0 || rep.Deleted != 0 {
		t.Fatalf("no changes = %+v, want 2 unchanged", rep)
	}

	writeFile(t, dir, "a.md", "# A\n\nnaranja")
	rep = mustIndex(t, lib)
	if rep.Modified != 1 || rep.Unchanged != 1 || rep.Added != 0 || rep.Deleted != 0 {
		t.Fatalf("after modifying = %+v, want 1 modified and 1 unchanged", rep)
	}

	if err := os.Remove(filepath.Join(dir, "b.md")); err != nil {
		t.Fatal(err)
	}
	rep = mustIndex(t, lib)
	if rep.Deleted != 1 || rep.Unchanged != 1 || rep.Added != 0 || rep.Modified != 0 {
		t.Fatalf("after deleting = %+v, want 1 deleted and 1 unchanged", rep)
	}
}

func TestDeletedDocumentsDisappearFromSearch(t *testing.T) {
	lib, dir := tempLibrary(t)
	ctx := context.Background()
	writeFile(t, dir, "a.md", "# A\n\nmanzana")
	mustIndex(t, lib)
	if got, _ := lib.Search(ctx, "manzana"); len(got) != 1 {
		t.Fatalf("before deleting: %v", paths(got))
	}

	os.Remove(filepath.Join(dir, "a.md"))
	mustIndex(t, lib)

	if got, _ := lib.Search(ctx, "manzana"); len(got) != 0 {
		t.Fatalf("the deleted document is still searchable: %v", paths(got))
	}
}

func TestUnreadableDocumentIsReportedAsWarningAndTheRestIsIndexed(t *testing.T) {
	lib, dir := tempLibrary(t)
	writeFile(t, dir, "ok.md", "# Ok\n\nmanzana")
	// Bytes que no son UTF-8 válido: el documento está mal formado.
	if err := os.WriteFile(filepath.Join(dir, "roto.md"), []byte{'#', ' ', 0xff, 0xfe, 0xfd}, 0o644); err != nil {
		t.Fatal(err)
	}

	rep := mustIndex(t, lib)

	if rep.Added != 1 {
		t.Errorf("Added = %d, want 1 (solo ok.md)", rep.Added)
	}
	if len(rep.Warnings) != 1 || !strings.Contains(rep.Warnings[0], "roto.md") {
		t.Errorf("warnings = %v, want a warning mentioning roto.md", rep.Warnings)
	}
	if got, _ := lib.Search(context.Background(), "manzana"); len(got) != 1 {
		t.Errorf("the rest was not indexed: %v", paths(got))
	}
}

func TestDocumentThatBecomesUnreadableIsKeptNotDeleted(t *testing.T) {
	lib, dir := tempLibrary(t)
	writeFile(t, dir, "a.md", "# A\n\nmanzana")
	mustIndex(t, lib)

	// Ahora el archivo sigue en disco pero está mal formado.
	if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte{0xff, 0xfe}, 0o644); err != nil {
		t.Fatal(err)
	}
	rep := mustIndex(t, lib)

	if rep.Deleted != 0 || len(rep.Warnings) != 1 {
		t.Fatalf("report = %+v, want 0 borrados y 1 aviso", rep)
	}
	if got, _ := lib.Search(context.Background(), "manzana"); len(got) != 1 {
		t.Fatalf("the indexed version should be kept: %v", paths(got))
	}
}

func TestUnavailableSourceFolderDoesNotWipeItsIndexedDocuments(t *testing.T) {
	lib, dir := tempLibrary(t)
	ctx := context.Background()
	writeFile(t, dir, "docs/a.md", "# A\n\nmanzana")
	mustIndex(t, lib)

	// La carpeta de la Fuente desaparece (disco desmontado, ruta renombrada...).
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	rep := mustIndex(t, lib)

	if rep.Deleted != 0 {
		t.Errorf("Deleted = %d, want 0: the source cannot be read, its documents were not deleted", rep.Deleted)
	}
	if len(rep.Warnings) == 0 {
		t.Error("wanted a warning for the unreadable source")
	}
	if got, _ := lib.Search(ctx, "manzana"); len(got) != 1 {
		t.Errorf("the index was emptied: %v", paths(got))
	}
}

func TestConcurrentIndexRunsDoNotCountTheSameDocumentTwice(t *testing.T) {
	lib, dir := tempLibrary(t)
	const docs = 30
	for i := range docs {
		writeFile(t, dir, fmt.Sprintf("d%02d.md", i), fmt.Sprintf("# Doc %d\n\ntext %d\n", i, i))
	}
	var wg sync.WaitGroup
	reports := make([]library.IndexReport, 2)
	errs := make([]error, 2)
	for i := range reports {
		wg.Add(1)
		go func() {
			defer wg.Done()
			reports[i], errs[i] = lib.Index(context.Background())
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatalf("Index: %v", err)
		}
	}
	added := reports[0].Added + reports[1].Added
	unchanged := reports[0].Unchanged + reports[1].Unchanged
	if added != docs || unchanged != docs {
		t.Fatalf("reports = %+v, want %d added in total and the other run seeing them unchanged", reports, docs)
	}
}
