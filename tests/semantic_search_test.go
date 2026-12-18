package tests

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/DDuyn-ENC/library"
)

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
