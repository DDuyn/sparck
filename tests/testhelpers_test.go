package tests

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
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

// openFixture abre e indexa testdata/<name> como una Fuente llamada name.
func openFixture(t *testing.T, name string) *library.Library {
	t.Helper()
	src, _ := filepath.Abs(filepath.Join("testdata", name))
	lib, err := library.Open(library.Config{
		Index:   library.IndexConfig{Path: filepath.Join(t.TempDir(), "i.db")},
		Sources: []library.SourceConfig{{Name: name, Path: src}},
	})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { lib.Close() })
	mustIndex(t, lib)
	return lib
}

func mustContain(t *testing.T, body string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(body, w) {
			t.Errorf("la respuesta no contiene %q\n%s", w, body)
		}
	}
}

func mustNotContain(t *testing.T, body string, nots ...string) {
	t.Helper()
	for _, n := range nots {
		if strings.Contains(body, n) {
			t.Errorf("la respuesta no debería contener %q\n%s", n, body)
		}
	}
}

func kitServer(t *testing.T) func(method, path string, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	return serve(t, openSpeckit(t))
}

// countResults cuenta los resultados pintados en la página.
func countResults(body string) int { return strings.Count(body, `<article class="result"`) }

func removeFile(dir, name string) error { return os.Remove(filepath.Join(dir, name)) }
