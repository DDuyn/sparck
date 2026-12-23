package tests

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dduyn/sparck/internal/library"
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
		t.Fatalf("Search(%q): %d results for %s (total %d), want exactly 1", q, len(found), path, len(res))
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
			t.Errorf("the response does not contain %q\n%s", w, body)
		}
	}
}

func mustNotContain(t *testing.T, body string, nots ...string) {
	t.Helper()
	for _, n := range nots {
		if strings.Contains(body, n) {
			t.Errorf("the response should not contain %q\n%s", n, body)
		}
	}
}

func kitServer(t *testing.T) func(method, path string, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	return serve(t, openSpeckit(t))
}

// countResults cuenta los resultados pintados en la página.
func countResults(body string) int { return strings.Count(body, `<article class="result `) }

func removeFile(dir, name string) error { return os.Remove(filepath.Join(dir, name)) }

// concepts son los "sinónimos" del embedder falso: cada grupo es una dimensión
// del vector, de modo que dos textos se parecen si usan palabras del mismo
// grupo aunque no compartan ninguna. Las palabras van sin tildes y en minúsculas.
var concepts = [][]string{
	{"dinero", "cobros", "cobro", "facturacion", "pagos", "mensual"},
	{"login", "contrasena", "usuario", "sesion", "acceso"},
	{"desplegar", "despliegue", "deploy", "publicar"},
}

// fakeEmbedder es un library.Embedder determinista y sin red.
type fakeEmbedder struct {
	model   string
	gate    chan struct{} // si no es nil, Embed espera a que se cierre (o a que se cancele el contexto)
	entered chan struct{} // recibe un aviso la primera vez que se llama a Embed
	fail    atomic.Bool
	panics  atomic.Bool

	mu      sync.Mutex
	batches [][]string // los textos de cada llamada a Embed, en orden
}

func newFake(model string) *fakeEmbedder {
	return &fakeEmbedder{model: model, entered: make(chan struct{}, 1)}
}

func (f *fakeEmbedder) Model() string { return f.model }

func (f *fakeEmbedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	select {
	case f.entered <- struct{}{}:
	default:
	}
	if f.gate != nil {
		select {
		case <-f.gate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if f.panics.Load() {
		panic("the provider broke")
	}
	if f.fail.Load() {
		return nil, errors.New("the provider is not responding")
	}
	f.mu.Lock()
	f.batches = append(f.batches, append([]string(nil), texts...))
	f.mu.Unlock()

	out := make([][]float32, len(texts))
	for i, text := range texts {
		v := make([]float32, len(concepts))
		for _, word := range words(text) {
			for dim, group := range concepts {
				for _, g := range group {
					if word == g {
						v[dim]++
					}
				}
			}
		}
		out[i] = v
	}
	return out, nil
}

// calls devuelve los lotes recibidos hasta ahora.
func (f *fakeEmbedder) calls() [][]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([][]string(nil), f.batches...)
}

func (f *fakeEmbedder) reset() {
	f.mu.Lock()
	f.batches = nil
	f.mu.Unlock()
}

// documentTexts devuelve todos los textos embebidos, sin distinguir lotes.
func (f *fakeEmbedder) texts() []string {
	var all []string
	for _, b := range f.calls() {
		all = append(all, b...)
	}
	return all
}

func words(s string) []string {
	s = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ñ", "n").Replace(strings.ToLower(s))
	return strings.FieldsFunc(s, func(r rune) bool { return r < 'a' || r > 'z' })
}

// openSemantic abre e indexa un fixture con el embedder falso e. No espera a
// que terminen los embeddings.
func openSemantic(t *testing.T, fixture string, e library.Embedder, mutate ...func(*library.Config)) *library.Library {
	t.Helper()
	src, _ := filepath.Abs(filepath.Join("testdata", fixture))
	cfg := library.Config{
		Index:   library.IndexConfig{Path: filepath.Join(t.TempDir(), "i.db")},
		Sources: []library.SourceConfig{{Name: "kit", Path: src}},
	}
	for _, m := range mutate {
		m(&cfg)
	}
	lib, err := library.Open(cfg, library.WithEmbedder(e))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { lib.Close() })
	mustIndex(t, lib)
	return lib
}

func waitEmbeddings(t *testing.T, lib *library.Library) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := lib.WaitEmbeddings(ctx); err != nil {
		t.Fatalf("WaitEmbeddings: %v", err)
	}
}

func status(t *testing.T, lib *library.Library) library.Status {
	t.Helper()
	st, err := lib.Status(context.Background())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	return st
}

func searchPaths(t *testing.T, lib *library.Library, q string, filters ...library.Filter) []string {
	t.Helper()
	res, err := lib.Search(context.Background(), q, filters...)
	if err != nil {
		t.Fatalf("Search(%q): %v", q, err)
	}
	return paths(res)
}

const facturacion = "kit:specs/002-facturacion-mensual/spec.md"

// tempLibrarySemantic abre una biblioteca vacía sobre una carpeta temporal con un
// embedder falso y un tamaño de lote.
type semanticLib struct {
	*library.Library
	fake *fakeEmbedder
}

func tempLibrarySemantic(t *testing.T, fake *fakeEmbedder, batchSize int) (*semanticLib, string) {
	t.Helper()
	dir := t.TempDir()
	lib, err := library.Open(library.Config{
		Index:      library.IndexConfig{Path: filepath.Join(t.TempDir(), "i.db")},
		Sources:    []library.SourceConfig{{Name: "s", Path: dir}},
		Embeddings: library.EmbeddingsConfig{BatchSize: batchSize},
	}, library.WithEmbedder(fake))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lib.Close() })
	return &semanticLib{Library: lib, fake: fake}, dir
}

type syncBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// captureLog collects what the application logs during the test.
func captureLog(t *testing.T) (logged func() string) {
	t.Helper()
	buf, previous := &syncBuffer{}, log.Writer()
	log.SetOutput(buf)
	t.Cleanup(func() { log.SetOutput(previous) })
	return buf.String
}

// assertNoFileContains checks that no file under dir holds any of the texts.
func assertNoFileContains(t *testing.T, dir string, nots ...string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, not := range nots {
			if strings.Contains(string(raw), not) {
				t.Errorf("%s contains %q", path, not)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// historyPath is where the conversations file of e lives.
func (e *askEnv) historyPath() string {
	return filepath.Join(filepath.Dir(e.cfg.Index.Path), "conversations.db")
}

// historyBytes is everything on disk of the conversations file.
func (e *askEnv) historyBytes() []byte {
	e.t.Helper()
	files, err := filepath.Glob(e.historyPath() + "*")
	if err != nil {
		e.t.Fatal(err)
	}
	var all []byte
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			e.t.Fatal(err)
		}
		all = append(all, data...)
	}
	return all
}

var conversationField = regexp.MustCompile(`name="conversation" value="([^"]*)"`)

// conversationPath is the address of a saved conversation.
func conversationPath(number int64) string { return "/ask/" + strconv.FormatInt(number, 10) }

// The header of an open conversation: its way out, hidden while there is none.
const (
	hiddenNav = `<nav class="ask-nav" aria-label="Conversación" hidden>`
	shownNav  = `<nav class="ask-nav" aria-label="Conversación">`
)
