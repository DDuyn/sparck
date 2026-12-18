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
