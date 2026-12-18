package tests

import (
	"context"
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

// Mientras el Proveedor calcula el vector de un Fragmento, su Documento puede
// reindexarse: el Fragmento viejo se borra y el nuevo reutiliza su id. El vector
// del texto viejo no debe acabar asociado al texto nuevo.
func TestAVectorComputedForReplacedContentIsDiscarded(t *testing.T) {
	fake := newFake("fake-v1")
	fake.gate = make(chan struct{})
	lib, dir := tempLibrarySemantic(t, fake, 0)
	writeFile(t, dir, "a.md", "# A\n\ndinero y cobros")
	mustIndex(t, lib.Library)
	select {
	case <-fake.entered: // el trabajador ya tiene en manos el Fragmento viejo
	case <-time.After(5 * time.Second):
		t.Fatal("el trabajador no llegó a llamar al Proveedor")
	}

	writeFile(t, dir, "a.md", "# A\n\nlogin y acceso")
	mustIndex(t, lib.Library)
	close(fake.gate) // el Proveedor responde por fin
	waitEmbeddings(t, lib.Library)

	if got := searchPaths(t, lib.Library, "dinero"); len(got) != 0 {
		t.Errorf("'dinero' encuentra %v: se guardó el vector del texto viejo para el nuevo", got)
	}
	if got := searchPaths(t, lib.Library, "contrasena"); !reflect.DeepEqual(got, []string{"s:a.md"}) {
		t.Errorf("'contrasena' debería encontrar a.md por el texto nuevo: %v", got)
	}
	if st := status(t, lib.Library); st.Embeddings.Embedded != st.Chunks || st.Embeddings.Pending != 0 {
		t.Errorf("status = %+v chunks=%d", st.Embeddings, st.Chunks)
	}
}

func TestAProviderThatPanicsDoesNotTakeTheProcessDown(t *testing.T) {
	fake := newFake("fake-v1")
	fake.panics.Store(true)
	lib := openSemantic(t, "speckit", fake)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := lib.WaitEmbeddings(ctx)

	if err == nil || !strings.Contains(err.Error(), "panicked") {
		t.Fatalf("WaitEmbeddings err = %v, want un error que diga que el Proveedor entró en pánico", err)
	}
	if got := searchPaths(t, lib, "zafiro"); len(got) != 9 {
		t.Errorf("la búsqueda de texto debe seguir funcionando: %v", got)
	}

	// Cuando el Proveedor se recupera, el siguiente Index lo reintenta.
	fake.panics.Store(false)
	mustIndex(t, lib)
	waitEmbeddings(t, lib)
	if st := status(t, lib); st.Embeddings.Pending != 0 || st.Embeddings.Error != "" {
		t.Errorf("tras recuperarse: %+v", st.Embeddings)
	}
}
