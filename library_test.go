package library_test

import (
	"context"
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

func TestIndexAndSearchFindsDocumentsByText(t *testing.T) {
	lib := openBasic(t)
	ctx := context.Background()

	if _, err := lib.Index(ctx); err != nil {
		t.Fatalf("Index: %v", err)
	}

	got, err := lib.Search(ctx, "contraseña")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	want := []string{"basic:specs/001-login/spec.md"}
	if g := paths(got); len(g) != 1 || g[0] != want[0] {
		t.Fatalf("results = %v, want %v", g, want)
	}
}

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
		t.Fatalf("results = %v, want %v (sin node_modules ni .txt)", g, want)
	}
}

func TestSearchIgnoresCaseAndAccents(t *testing.T) {
	lib := openBasic(t)
	ctx := context.Background()
	if _, err := lib.Index(ctx); err != nil {
		t.Fatal(err)
	}

	got, err := lib.Search(ctx, "CONFIGURACION")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("results = %v, want 2 documentos", paths(got))
	}
}

func TestOpenRejectsInvalidConfig(t *testing.T) {
	src, _ := filepath.Abs(filepath.Join("testdata", "basic"))
	idx := library.IndexConfig{Path: filepath.Join(t.TempDir(), "index.db")}

	cases := []struct {
		name    string
		sources []library.SourceConfig
		wantMsg string
	}{
		{"sin fuentes", nil, "at least one source"},
		{"fuente sin nombre", []library.SourceConfig{{Path: src}}, "name"},
		{"fuente sin ruta", []library.SourceConfig{{Name: "a"}}, "path"},
		{"ruta inexistente", []library.SourceConfig{{Name: "a", Path: filepath.Join(src, "no-existe")}}, "does not exist"},
		{"nombres duplicados", []library.SourceConfig{{Name: "a", Path: src}, {Name: "a", Path: src}}, "duplicate"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lib, err := library.Open(library.Config{Index: idx, Sources: tc.sources})
			if err == nil {
				lib.Close()
				t.Fatal("Open devolvió nil, quería error")
			}
			if !strings.Contains(err.Error(), tc.wantMsg) {
				t.Fatalf("error = %q, debería mencionar %q", err, tc.wantMsg)
			}
		})
	}
}

func TestLoadConfigReadsYAMLAndResolvesRelativePaths(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	yaml := "index:\n  path: data/index.db\nsources:\n  - name: mine\n    path: docs\n"
	cfgPath := filepath.Join(dir, "library.yaml")
	if err := os.WriteFile(cfgPath, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := library.LoadConfig(cfgPath)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}

	if want := filepath.Join(dir, "data", "index.db"); cfg.Index.Path != want {
		t.Errorf("index path = %q, want %q", cfg.Index.Path, want)
	}
	if len(cfg.Sources) != 1 || cfg.Sources[0].Name != "mine" ||
		cfg.Sources[0].Path != filepath.Join(dir, "docs") {
		t.Errorf("sources = %+v", cfg.Sources)
	}
	lib, err := library.Open(cfg)
	if err != nil {
		t.Fatalf("la config cargada debería abrir: %v", err)
	}
	lib.Close()
}

func TestLoadConfigFailsOnMissingFile(t *testing.T) {
	if _, err := library.LoadConfig(filepath.Join(t.TempDir(), "nope.yaml")); err == nil {
		t.Fatal("quería error por archivo inexistente")
	}
}
