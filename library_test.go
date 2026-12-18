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

func TestSearchEmptyQueryReturnsNothing(t *testing.T) {
	lib := openBasic(t)
	ctx := context.Background()
	if _, err := lib.Index(ctx); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"", "   "} {
		got, err := lib.Search(ctx, q)
		if err != nil {
			t.Fatalf("Search(%q): %v", q, err)
		}
		if len(got) != 0 {
			t.Fatalf("Search(%q) = %v, want vacío", q, paths(got))
		}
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
		t.Errorf("contenido nuevo no encontrado: %v", paths(got))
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
		t.Fatalf("results = %v, want solo constitution.md (docs excluido por el usuario, node_modules por defecto)", g)
	}
}

func TestLoadConfigAppliesServerAddressDefault(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "library.yaml")
	if err := os.WriteFile(cfgPath, []byte("sources:\n  - name: a\n    path: .\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := library.LoadConfig(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.Addr != "127.0.0.1:7777" {
		t.Fatalf("server addr = %q, want 127.0.0.1:7777", cfg.Server.Addr)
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
		t.Fatalf("reabrir un índice existente: %v", err)
	}
	defer second.Close()
	if got, _ := second.Search(ctx, "contraseña"); len(got) != 1 {
		t.Fatalf("tras reabrir, results = %v, want 1", paths(got))
	}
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

func TestIndexReportsAddedModifiedDeletedAndUnchanged(t *testing.T) {
	lib, dir := tempLibrary(t)
	writeFile(t, dir, "a.md", "# A\n\nmanzana")
	writeFile(t, dir, "b.md", "# B\n\npera")

	rep := mustIndex(t, lib)
	if rep.Added != 2 || rep.Modified != 0 || rep.Deleted != 0 || rep.Unchanged != 0 {
		t.Fatalf("primera pasada = %+v, want 2 añadidos", rep)
	}

	rep = mustIndex(t, lib)
	if rep.Unchanged != 2 || rep.Added != 0 || rep.Modified != 0 || rep.Deleted != 0 {
		t.Fatalf("sin cambios = %+v, want 2 sin cambios", rep)
	}

	writeFile(t, dir, "a.md", "# A\n\nnaranja")
	rep = mustIndex(t, lib)
	if rep.Modified != 1 || rep.Unchanged != 1 || rep.Added != 0 || rep.Deleted != 0 {
		t.Fatalf("tras modificar = %+v, want 1 modificado y 1 sin cambios", rep)
	}

	if err := os.Remove(filepath.Join(dir, "b.md")); err != nil {
		t.Fatal(err)
	}
	rep = mustIndex(t, lib)
	if rep.Deleted != 1 || rep.Unchanged != 1 || rep.Added != 0 || rep.Modified != 0 {
		t.Fatalf("tras borrar = %+v, want 1 borrado y 1 sin cambios", rep)
	}
}

func TestDeletedDocumentsDisappearFromSearch(t *testing.T) {
	lib, dir := tempLibrary(t)
	ctx := context.Background()
	writeFile(t, dir, "a.md", "# A\n\nmanzana")
	mustIndex(t, lib)
	if got, _ := lib.Search(ctx, "manzana"); len(got) != 1 {
		t.Fatalf("antes de borrar: %v", paths(got))
	}

	os.Remove(filepath.Join(dir, "a.md"))
	mustIndex(t, lib)

	if got, _ := lib.Search(ctx, "manzana"); len(got) != 0 {
		t.Fatalf("el documento borrado sigue buscable: %v", paths(got))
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
		t.Errorf("warnings = %v, want un aviso que mencione roto.md", rep.Warnings)
	}
	if got, _ := lib.Search(context.Background(), "manzana"); len(got) != 1 {
		t.Errorf("el resto no se indexó: %v", paths(got))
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
		t.Fatalf("la versión indexada debería conservarse: %v", paths(got))
	}
}

func TestLoadConfigDefaultIndexPathLivesNextToTheConfigFile(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "library.yaml")
	if err := os.WriteFile(cfgPath, []byte("sources:\n  - name: a\n    path: .\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := library.LoadConfig(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, ".library", "index.db"); cfg.Index.Path != want {
		t.Fatalf("index path = %q, want %q", cfg.Index.Path, want)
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
		t.Errorf("Deleted = %d, want 0: no se puede leer la Fuente, no es que los documentos se hayan borrado", rep.Deleted)
	}
	if len(rep.Warnings) == 0 {
		t.Error("quería un aviso por la Fuente ilegible")
	}
	if got, _ := lib.Search(ctx, "manzana"); len(got) != 1 {
		t.Errorf("el índice se vació: %v", paths(got))
	}
}
