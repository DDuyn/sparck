package library_test

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/DDuyn-ENC/library"
)

// openBasic abre una biblioteca sobre testdata/basic con índice temporal.
func openBasic(t *testing.T) *library.Library {
	t.Helper()
	src, err := filepath.Abs(filepath.Join("testdata", "basic"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := library.Config{
		Index:   library.IndexConfig{Path: filepath.Join(t.TempDir(), "index.db")},
		Sources: []library.SourceConfig{{Name: "basic", Path: src}},
	}
	lib, err := library.Open(cfg)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { lib.Close() })
	return lib
}

func paths(results []library.Result) []string {
	var out []string
	for _, r := range results {
		out = append(out, r.Source+":"+r.Path)
	}
	sort.Strings(out)
	return out
}

// tempLibrary abre una biblioteca sobre una carpeta temporal editable.
func tempLibrary(t *testing.T) (lib *library.Library, dir string) {
	t.Helper()
	dir = t.TempDir()
	lib, err := library.Open(library.Config{
		Index:   library.IndexConfig{Path: filepath.Join(t.TempDir(), "i.db")},
		Sources: []library.SourceConfig{{Name: "s", Path: dir}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lib.Close() })
	return lib, dir
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustIndex(t *testing.T, lib *library.Library) library.IndexReport {
	t.Helper()
	rep, err := lib.Index(context.Background())
	if err != nil {
		t.Fatalf("Index: %v", err)
	}
	return rep
}

func openSpeckit(t *testing.T, mutate ...func(*library.Config)) *library.Library {
	t.Helper()
	src, _ := filepath.Abs(filepath.Join("testdata", "speckit"))
	cfg := library.Config{
		Index:   library.IndexConfig{Path: filepath.Join(t.TempDir(), "i.db")},
		Sources: []library.SourceConfig{{Name: "kit", Path: src}},
	}
	for _, m := range mutate {
		m(&cfg)
	}
	lib, err := library.Open(cfg)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { lib.Close() })
	mustIndex(t, lib)
	return lib
}

// byPath busca "zafiro" (palabra presente en todos los fixtures de speckit) y
// devuelve los resultados indexados por ruta.
func byPath(t *testing.T, lib *library.Library, filters ...library.Filter) map[string]library.Result {
	t.Helper()
	res, err := lib.Search(context.Background(), "zafiro", filters...)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	m := map[string]library.Result{}
	for _, r := range res {
		m[r.Path] = r
	}
	return m
}

func withRules(rules ...library.ClassifyRule) func(*library.Config) {
	return func(c *library.Config) { c.Classify = rules }
}
