package tests

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DDuyn-ENC/library"
)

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
	model string
	gate  chan struct{} // si no es nil, Embed espera a que se cierre (o a que se cancele el contexto)
	fail  atomic.Bool

	mu      sync.Mutex
	batches [][]string // los textos de cada llamada a Embed, en orden
}

func newFake(model string) *fakeEmbedder { return &fakeEmbedder{model: model} }

func (f *fakeEmbedder) Model() string { return f.model }

func (f *fakeEmbedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	if f.gate != nil {
		select {
		case <-f.gate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if f.fail.Load() {
		return nil, errors.New("el proveedor no responde")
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

func TestSemanticSearchFindsDocumentsThatShareNoWordsWithTheQuery(t *testing.T) {
	lib := openSemantic(t, "speckit", newFake("fake-v1"))
	waitEmbeddings(t, lib)

	// "dinero" no aparece en ningún documento: solo la semántica lo relaciona con "cobros"/"facturación".
	got := searchPaths(t, lib, "dinero")

	if want := []string{facturacion}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Search(dinero) = %v, want %v", got, want)
	}
}

func TestSemanticResultsCarryTheirSectionAndASnippetWithoutHighlights(t *testing.T) {
	lib := openSemantic(t, "speckit", newFake("fake-v1"))
	waitEmbeddings(t, lib)

	res, _ := lib.Search(context.Background(), "dinero")

	if len(res) != 1 {
		t.Fatalf("resultados = %d", len(res))
	}
	r := res[0]
	if r.Title != "Facturación mensual" || r.Breadcrumb != "Otro encabezado" || r.Anchor != "otro-encabezado" {
		t.Errorf("título/breadcrumb/ancla: %q %q %q", r.Title, r.Breadcrumb, r.Anchor)
	}
	var text strings.Builder
	for _, s := range r.Snippet {
		if s.Match {
			t.Errorf("un resultado semántico no tiene coincidencias de texto que resaltar: %+v", r.Snippet)
		}
		text.WriteString(s.Text)
	}
	if !strings.Contains(text.String(), "cobros cada mes") {
		t.Errorf("el snippet debería traer el arranque de la sección: %q", text.String())
	}
}

func TestTextMatchesStillWinTheirHighlightedSnippetWhenSemanticsAgree(t *testing.T) {
	lib := openSemantic(t, "speckit", newFake("fake-v1"))
	waitEmbeddings(t, lib)

	// "cobros" está en el texto y en el concepto: un solo resultado, con snippet resaltado.
	res, _ := lib.Search(context.Background(), "cobros")

	if len(res) != 1 || res[0].Path != "specs/002-facturacion-mensual/spec.md" {
		t.Fatalf("resultados = %v", paths(res))
	}
	var matches []string
	for _, s := range res[0].Snippet {
		if s.Match {
			matches = append(matches, s.Text)
		}
	}
	if !reflect.DeepEqual(matches, []string{"cobros"}) {
		t.Errorf("coincidencias resaltadas = %v, want [cobros]", matches)
	}
}

func TestPlainTextQueriesKeepWorkingWithSemanticsEnabled(t *testing.T) {
	lib := openSemantic(t, "speckit", newFake("fake-v1"))
	waitEmbeddings(t, lib)

	// "zafiro" no está en ningún concepto: el vector de la consulta es nulo, sin ruido semántico.
	if got := searchPaths(t, lib, "zafiro"); len(got) != 9 {
		t.Errorf("zafiro: %d documentos, want 9: %v", len(got), got)
	}
}

func TestSemanticSearchHonoursFilters(t *testing.T) {
	lib := openSemantic(t, "speckit", newFake("fake-v1"))
	waitEmbeddings(t, lib)

	if got := searchPaths(t, lib, "dinero", library.OfType("spec")); !reflect.DeepEqual(got, []string{facturacion}) {
		t.Errorf("type=spec: %v", got)
	}
	for name, f := range map[string]library.Filter{
		"type=plan":   library.OfType("plan"),
		"spec=001":    library.Spec("001"),
		"source=otra": library.Source("otra"),
	} {
		if got := searchPaths(t, lib, "dinero", f); len(got) != 0 {
			t.Errorf("%s: %v, want ninguno", name, got)
		}
	}
}

func TestWithoutAnEmbedderSearchIsTextOnly(t *testing.T) {
	lib := openSpeckit(t) // sin proveedor: "none"

	if got := searchPaths(t, lib, "dinero"); len(got) != 0 {
		t.Errorf("sin semántica 'dinero' no debería encontrar nada: %v", got)
	}
	st := status(t, lib)
	if st.Embeddings.Enabled || st.Embeddings.Pending != 0 {
		t.Errorf("status = %+v", st.Embeddings)
	}
	// WaitEmbeddings no espera a nada.
	if err := lib.WaitEmbeddings(context.Background()); err != nil {
		t.Errorf("WaitEmbeddings sin proveedor: %v", err)
	}
}

func TestIndexingAndSearchingDoNotWaitForEmbeddings(t *testing.T) {
	fake := newFake("fake-v1")
	fake.gate = make(chan struct{}) // el proveedor está "colgado"
	done := make(chan struct{})
	var lib *library.Library
	go func() {
		defer close(done)
		lib = openSemantic(t, "speckit", fake) // Index incluido
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Index se quedó esperando a los embeddings")
	}

	// Con el proveedor colgado la búsqueda de texto funciona y los embeddings constan como pendientes.
	if got := searchPaths(t, lib, "zafiro"); len(got) != 9 {
		t.Errorf("búsqueda de texto con embeddings pendientes: %d documentos, want 9", len(got))
	}
	if got := searchPaths(t, lib, "dinero"); len(got) != 0 {
		t.Errorf("sin vectores todavía no hay semántica: %v", got)
	}
	st := status(t, lib)
	if !st.Embeddings.Enabled || st.Embeddings.Pending == 0 || st.Embeddings.Pending != st.Chunks {
		t.Errorf("status = %+v (chunks %d)", st.Embeddings, st.Chunks)
	}

	// El proveedor responde: los embeddings se completan en segundo plano y la semántica aparece.
	close(fake.gate)
	waitEmbeddings(t, lib)
	if got := searchPaths(t, lib, "dinero"); !reflect.DeepEqual(got, []string{facturacion}) {
		t.Errorf("tras completar: %v", got)
	}
	if st := status(t, lib); st.Embeddings.Pending != 0 || st.Embeddings.Embedded != st.Chunks {
		t.Errorf("status final = %+v (chunks %d)", st.Embeddings, st.Chunks)
	}
}

func TestClosingDoesNotHangOnAStuckProvider(t *testing.T) {
	fake := newFake("fake-v1")
	fake.gate = make(chan struct{}) // nunca se abre
	lib := openSemantic(t, "speckit", fake)

	closed := make(chan struct{})
	go func() { lib.Close(); close(closed) }()

	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("Close se quedó esperando al proveedor")
	}
}

func TestEmbeddingsAreComputedInBatchesOfTheConfiguredSize(t *testing.T) {
	lib, dir := tempLibrarySemantic(t, newFake("fake-v1"), 10)
	for i := 0; i < 25; i++ {
		writeFile(t, dir, "d"+string(rune('a'+i))+".md", "# Doc\n\ntexto")
	}
	fake := lib.fake
	mustIndex(t, lib.Library)
	waitEmbeddings(t, lib.Library)

	var sizes []int
	for _, b := range fake.calls() {
		sizes = append(sizes, len(b))
	}
	if want := []int{10, 10, 5}; !reflect.DeepEqual(sizes, want) {
		t.Errorf("tamaños de lote = %v, want %v", sizes, want)
	}
}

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

func TestEmbeddedTextIsTitleBreadcrumbAndContent(t *testing.T) {
	fake := newFake("fake-v1")
	lib, dir := tempLibrarySemantic(t, fake, 0)
	writeFile(t, dir, "a.md", "---\ntitle: Título del frontmatter\n---\n# Encabezado\n\n## Sub\n\ncuerpo de la sección\n")
	writeFile(t, dir, "b.md", "# Solo H1\n\ntexto del H1\n")
	writeFile(t, dir, "c.md", "sin encabezados, solo texto")
	mustIndex(t, lib.Library)
	waitEmbeddings(t, lib.Library)

	got := map[string]bool{}
	for _, text := range fake.texts() {
		got[text] = true
	}
	for _, want := range []string{
		"Título del frontmatter › Encabezado › Sub\n\ncuerpo de la sección", // título › ruta + contenido
		"Solo H1\n\ntexto del H1",          // el título ya abre la ruta: no se repite
		"c\n\nsin encabezados, solo texto", // sin ruta: el título (nombre de archivo) + contenido
	} {
		if !got[want] {
			t.Errorf("no se embebió %q\nembebidos: %q", want, fake.texts())
		}
	}
}

func TestOnlyNewOrModifiedDocumentsAreEmbeddedAgain(t *testing.T) {
	fake := newFake("fake-v1")
	lib, dir := tempLibrarySemantic(t, fake, 0)
	writeFile(t, dir, "a.md", "# A\n\ntexto de a")
	writeFile(t, dir, "b.md", "# B\n\ntexto de b")
	mustIndex(t, lib.Library)
	waitEmbeddings(t, lib.Library)
	fake.reset()

	// Sin cambios: nada que embeber.
	mustIndex(t, lib.Library)
	waitEmbeddings(t, lib.Library)
	if n := len(fake.texts()); n != 0 {
		t.Fatalf("sin cambios se embebieron %d textos", n)
	}

	// Solo cambia a.md: solo se embebe a.md.
	writeFile(t, dir, "a.md", "# A\n\ntexto nuevo de a")
	mustIndex(t, lib.Library)
	waitEmbeddings(t, lib.Library)
	if got := fake.texts(); len(got) != 1 || !strings.Contains(got[0], "texto nuevo de a") {
		t.Errorf("tras modificar a.md se embebió %q", got)
	}
}

func TestDeletingADocumentDropsItsEmbeddings(t *testing.T) {
	fake := newFake("fake-v1")
	lib, dir := tempLibrarySemantic(t, fake, 0)
	writeFile(t, dir, "a.md", "# A\n\ntexto")
	writeFile(t, dir, "b.md", "# B\n\ntexto")
	mustIndex(t, lib.Library)
	waitEmbeddings(t, lib.Library)

	if err := removeFile(dir, "a.md"); err != nil {
		t.Fatal(err)
	}
	mustIndex(t, lib.Library)
	waitEmbeddings(t, lib.Library)

	st := status(t, lib.Library)
	if st.Chunks != 1 || st.Embeddings.Embedded != 1 || st.Embeddings.Pending != 0 {
		t.Errorf("status = %+v chunks=%d: no debe quedar el embedding del documento borrado", st.Embeddings, st.Chunks)
	}
}

func TestChangingTheModelInvalidatesAndRecomputesEveryVector(t *testing.T) {
	src, _ := filepath.Abs(filepath.Join("testdata", "speckit"))
	cfg := library.Config{
		Index:   library.IndexConfig{Path: filepath.Join(t.TempDir(), "i.db")},
		Sources: []library.SourceConfig{{Name: "kit", Path: src}},
	}
	open := func(e *fakeEmbedder) *library.Library {
		lib, err := library.Open(cfg, library.WithEmbedder(e))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { lib.Close() })
		mustIndex(t, lib)
		waitEmbeddings(t, lib)
		return lib
	}

	v1 := newFake("fake-v1")
	first := open(v1)
	chunks := status(t, first).Chunks
	if n := len(v1.texts()); n != chunks {
		t.Fatalf("v1 embebió %d textos, hay %d Fragmentos", n, chunks)
	}
	first.Close()

	// Mismo índice, otro modelo: los vectores del anterior no valen y se recalculan todos.
	v2 := newFake("fake-v2")
	second := open(v2)
	if n := len(v2.texts()); n != chunks {
		t.Errorf("v2 embebió %d textos, want %d (todos)", n, chunks)
	}
	st := status(t, second)
	if st.Embeddings.Model != "fake-v2" || st.Embeddings.Embedded != chunks || st.Embeddings.Pending != 0 {
		t.Errorf("status = %+v", st.Embeddings)
	}
	if got := searchPaths(t, second, "dinero"); !reflect.DeepEqual(got, []string{facturacion}) {
		t.Errorf("la semántica debería funcionar con el modelo nuevo: %v", got)
	}

	// Reabrir con el mismo modelo no recalcula nada.
	second.Close()
	again := newFake("fake-v2")
	open(again)
	if n := len(again.texts()); n != 0 {
		t.Errorf("con el mismo modelo se recalcularon %d textos", n)
	}
}

func TestAProviderThatFailsDegradesToTextSearchWithoutErrors(t *testing.T) {
	fake := newFake("fake-v1")
	lib := openSemantic(t, "speckit", fake)
	waitEmbeddings(t, lib) // con los vectores ya calculados...

	fake.fail.Store(true) // ...el proveedor se cae
	if got := searchPaths(t, lib, "cobros"); !reflect.DeepEqual(got, []string{facturacion}) {
		t.Errorf("con el proveedor caído la búsqueda de texto debe seguir funcionando: %v", got)
	}
	if got := searchPaths(t, lib, "dinero"); len(got) != 0 {
		t.Errorf("sin proveedor no hay semántica, pero tampoco error: %v", got)
	}
}

func TestAFailingProviderLeavesEmbeddingsPendingAndReportsTheError(t *testing.T) {
	fake := newFake("fake-v1")
	fake.fail.Store(true)
	lib := openSemantic(t, "speckit", fake)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := lib.WaitEmbeddings(ctx)

	if err == nil || !strings.Contains(err.Error(), "no responde") {
		t.Fatalf("WaitEmbeddings err = %v, want el error del proveedor", err)
	}
	st := status(t, lib)
	if st.Embeddings.Pending == 0 || !strings.Contains(st.Embeddings.Error, "no responde") {
		t.Errorf("status = %+v", st.Embeddings)
	}
	// La búsqueda de texto sigue funcionando.
	if got := searchPaths(t, lib, "zafiro"); len(got) != 9 {
		t.Errorf("zafiro: %v", got)
	}

	// El proveedor vuelve: el siguiente Index lo reintenta y se completa.
	fake.fail.Store(false)
	mustIndex(t, lib)
	waitEmbeddings(t, lib)
	if st := status(t, lib); st.Embeddings.Pending != 0 || st.Embeddings.Error != "" {
		t.Errorf("tras recuperarse: %+v", st.Embeddings)
	}
	if got := searchPaths(t, lib, "dinero"); !reflect.DeepEqual(got, []string{facturacion}) {
		t.Errorf("tras recuperarse: %v", got)
	}
}

func TestStatusCountsDocumentsAndChunks(t *testing.T) {
	lib := openSpeckit(t)

	st := status(t, lib)

	if st.Documents != 9 || st.Chunks < 9 {
		t.Errorf("status = %+v", st)
	}
}

func TestSearchingWhileIndexingAndEmbeddingNeverFails(t *testing.T) {
	fake := newFake("fake-v1")
	lib, dir := tempLibrarySemantic(t, fake, 5)
	for i := 0; i < 150; i++ {
		writeFile(t, dir, fmt.Sprintf("d%03d.md", i), fmt.Sprintf("# Doc %d\n\nlogin y cobros número %d\n", i, i))
	}

	stop := make(chan struct{})
	var searches, failures atomic.Int64
	var firstErr atomic.Value
	var wg sync.WaitGroup
	for w := 0; w < 3; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				for _, q := range []string{"login", "dinero", "cobros"} {
					if _, err := lib.Search(context.Background(), q); err != nil {
						failures.Add(1)
						firstErr.CompareAndSwap(nil, err.Error())
					}
					searches.Add(1)
				}
			}
		}()
	}

	// Mientras se busca: indexar (escribe documentos) y calcular embeddings (escribe vectores).
	mustIndex(t, lib.Library)
	waitEmbeddings(t, lib.Library)
	for i := 0; i < 10; i++ { // y reindexar con cambios a la vez que el trabajador sigue escribiendo
		writeFile(t, dir, fmt.Sprintf("d%03d.md", i), fmt.Sprintf("# Doc %d\n\nlogin cambiado %d\n", i, i))
	}
	mustIndex(t, lib.Library)
	waitEmbeddings(t, lib.Library)
	close(stop)
	wg.Wait()

	if failures.Load() != 0 {
		t.Fatalf("%d búsquedas fallaron de %d; la primera: %v", failures.Load(), searches.Load(), firstErr.Load())
	}
	if searches.Load() == 0 {
		t.Fatal("no se ejecutó ninguna búsqueda")
	}
}
