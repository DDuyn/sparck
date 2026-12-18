package tests

import (
	"context"
	"github.com/dduyn/sparck/internal/library"
	"path/filepath"
	"testing"
)

// reconfigured returns the configuration of the library opened by tempLibrary
// with the given sources.
func configWith(t *testing.T, sources ...library.SourceConfig) library.Config {
	t.Helper()
	return library.Config{
		Index:   library.IndexConfig{Path: filepath.Join(t.TempDir(), "i.db")},
		Sources: sources,
	}
}

func TestReconfigureRejectsAnInvalidConfigurationAndChangesNothing(t *testing.T) {
	lib, dir := tempLibrary(t)
	writeFile(t, dir, "a.md", "# Alpha\n\nzafiro\n")
	mustIndex(t, lib)

	bad := configWith(t, library.SourceConfig{Name: "s", Path: filepath.Join(dir, "missing")})
	if _, err := lib.Reconfigure(context.Background(), bad); err == nil {
		t.Fatal("Reconfigure: want an error for a source folder that does not exist")
	}

	res, err := lib.Search(context.Background(), "zafiro")
	if err != nil {
		t.Fatal(err)
	}
	if got := paths(res); len(got) != 1 || got[0] != "s:a.md" {
		t.Fatalf("after a rejected Reconfigure the index changed: %v", got)
	}
}

func TestReconfigureAddsASourceAndIndexesItsDocuments(t *testing.T) {
	lib, dir := tempLibrary(t)
	writeFile(t, dir, "a.md", "# Alpha\n\nzafiro\n")
	mustIndex(t, lib)
	other := t.TempDir()
	writeFile(t, other, "b.md", "# Beta\n\nzafiro\n")

	cfg := configWith(t,
		library.SourceConfig{Name: "s", Path: dir},
		library.SourceConfig{Name: "t", Path: other})
	rep, err := lib.Reconfigure(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Reconfigure: %v", err)
	}
	if rep.Added != 1 || rep.Unchanged != 1 {
		t.Fatalf("report = %+v, want 1 added and 1 unchanged", rep)
	}
	res, err := lib.Search(context.Background(), "zafiro")
	if err != nil {
		t.Fatal(err)
	}
	if got := paths(res); len(got) != 2 || got[0] != "s:a.md" || got[1] != "t:b.md" {
		t.Fatalf("search after adding a source: %v", got)
	}
	ov, err := lib.Overview(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(ov.Sources) != 2 {
		t.Fatalf("overview lists %d sources, want 2", len(ov.Sources))
	}
}

func TestReconfigureRemovingASourceDropsItsDocumentsChunksAndLinks(t *testing.T) {
	lib, dir := tempLibrary(t)
	writeFile(t, dir, "a.md", "# Alpha\n\nzafiro [b](b.md)\n")
	writeFile(t, dir, "b.md", "# Beta\n\nzafiro\n")
	other := t.TempDir()
	writeFile(t, other, "c.md", "# Gamma\n\nzafiro\n")
	cfg := configWith(t,
		library.SourceConfig{Name: "s", Path: dir},
		library.SourceConfig{Name: "t", Path: other})
	if _, err := lib.Reconfigure(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	before, _ := lib.Status(context.Background())

	rep, err := lib.Reconfigure(context.Background(), configWith(t, library.SourceConfig{Name: "t", Path: other}))
	if err != nil {
		t.Fatalf("Reconfigure: %v", err)
	}
	if rep.Deleted != 2 {
		t.Fatalf("report = %+v, want 2 deleted", rep)
	}
	res, _ := lib.Search(context.Background(), "zafiro")
	if got := paths(res); len(got) != 1 || got[0] != "t:c.md" {
		t.Fatalf("search after removing a source: %v", got)
	}
	if _, err := lib.Doc(context.Background(), "s", "a.md"); err == nil {
		t.Fatal("Doc of a removed source: want ErrNotFound")
	}
	after, _ := lib.Status(context.Background())
	if after.Documents != 1 || after.Chunks >= before.Chunks {
		t.Fatalf("status before %+v, after %+v: the removed source's documents and chunks should be gone", before, after)
	}
}
