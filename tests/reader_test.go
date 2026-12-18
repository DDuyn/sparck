package tests

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/DDuyn-ENC/library/internal/library"
)

// dumpTree pinta el árbol con una línea por nodo, sangrada por nivel.
func dumpTree(nodes []*library.TreeNode, indent string) string {
	var b strings.Builder
	for _, n := range nodes {
		label := string(n.Kind) + ":" + n.Name
		if n.Kind == library.NodeDoc {
			label += " (" + n.Path + ")"
		}
		b.WriteString(indent + label + "\n")
		b.WriteString(dumpTree(n.Children, indent+"  "))
	}
	return b.String()
}

func TestTreeGroupsBySourceThenTypeThenFolder(t *testing.T) {
	lib := openFixture(t, "reader")

	tree, err := lib.Tree(context.Background())
	if err != nil {
		t.Fatalf("Tree: %v", err)
	}

	want := `source:reader
  type:spec
    folder:specs/001-login
      doc:Spec de login (specs/001-login/spec.md)
  type:doc
    folder:docs
      doc:Guía de uso (docs/guía de uso.md)
    folder:notes
      doc:Nota con metadatos (notes/with-frontmatter.md)
    doc:Lector de prueba (README.md)
    doc:Peligro (unsafe.md)
`
	if got := dumpTree(tree, ""); got != want {
		t.Errorf("tree:\n%s\nwant:\n%s", got, want)
	}
	// Todos los nodos saben a qué Fuente pertenecen.
	var walk func(ns []*library.TreeNode)
	walk = func(ns []*library.TreeNode) {
		for _, n := range ns {
			if n.Source != "reader" {
				t.Errorf("node %s:%s with Source=%q", n.Kind, n.Name, n.Source)
			}
			walk(n.Children)
		}
	}
	walk(tree)
}

func TestTreeKeepsConfiguredSourceOrderAndEmptyLibraryHasNoTree(t *testing.T) {
	dirB, dirA := t.TempDir(), t.TempDir()
	writeFile(t, dirB, "b.md", "# B\n\nx")
	writeFile(t, dirA, "a.md", "# A\n\nx")
	lib, err := library.Open(library.Config{
		Index: library.IndexConfig{Path: filepath.Join(t.TempDir(), "i.db")},
		// Orden de la configuración: z antes que a (no alfabético).
		Sources: []library.SourceConfig{{Name: "z", Path: dirB}, {Name: "a", Path: dirA}},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	ctx := context.Background()

	if tree, _ := lib.Tree(ctx); len(tree) != 0 {
		t.Errorf("before indexing: %d nodes, want 0", len(tree))
	}
	mustIndex(t, lib)
	tree, _ := lib.Tree(ctx)
	if len(tree) != 2 || tree[0].Name != "z" || tree[1].Name != "a" {
		t.Errorf("source order: %s", dumpTree(tree, ""))
	}
}

func TestDocReturnsMetadataAndRenderedMarkdown(t *testing.T) {
	lib := openFixture(t, "reader")

	d, err := lib.Doc(context.Background(), "reader", "specs/001-login/spec.md")
	if err != nil {
		t.Fatalf("Doc: %v", err)
	}

	if d.Source != "reader" || d.Path != "specs/001-login/spec.md" || d.Type != "spec" ||
		d.Title != "Spec de login" || d.SpecID != "001" || d.SpecSlug != "login" {
		t.Errorf("metadatos: %+v", d)
	}
	for _, want := range []string{
		`<h1 id="spec-de-login">`,
		`<h2 id="requisitos">`,
		`<table>`,                  // GFM: tablas
		`type="checkbox"`,          // GFM: listas de tareas
		`class="language-mermaid"`, // el diagrama llega sin tocar, para renderizarlo en el cliente
		`class="language-go"`,
	} {
		if !strings.Contains(d.HTML, want) {
			t.Errorf("the HTML does not contain %q", want)
		}
	}
}

func TestDocTableOfContentsListsTheHeadings(t *testing.T) {
	lib := openFixture(t, "reader")

	d, _ := lib.Doc(context.Background(), "reader", "specs/001-login/spec.md")

	want := []library.TOCEntry{
		{Level: 1, Text: "Spec de login", ID: "spec-de-login"},
		{Level: 2, Text: "Requisitos", ID: "requisitos"},
		{Level: 2, Text: "Diagrama", ID: "diagrama"}, // el `# ...` de dentro del código no cuenta
	}
	if !reflect.DeepEqual(d.TOC, want) {
		t.Errorf("TOC = %+v, want %+v", d.TOC, want)
	}
}

func TestDocFrontmatterIsExposedAndNotRendered(t *testing.T) {
	lib := openFixture(t, "reader")

	d, _ := lib.Doc(context.Background(), "reader", "notes/with-frontmatter.md")

	if d.Title != "Nota con metadatos" || d.Frontmatter["status"] != "draft" {
		t.Errorf("title=%q frontmatter=%v", d.Title, d.Frontmatter)
	}
	if strings.Contains(d.HTML, "status") || strings.Contains(d.HTML, "---") {
		t.Errorf("the frontmatter must not appear in the HTML:\n%s", d.HTML)
	}
	if !strings.Contains(d.HTML, `<h1 id="encabezado">`) {
		t.Errorf("the document body is missing:\n%s", d.HTML)
	}
}

func TestDocRewritesRelativeMarkdownLinksToAppRoutes(t *testing.T) {
	lib := openFixture(t, "reader")

	d, _ := lib.Doc(context.Background(), "reader", "README.md")

	for _, want := range []string{
		`href="/doc/reader/specs/001-login/spec.md#requisitos"`,    // relativo, con ancla
		`href="/doc/reader/docs/gu%C3%ADa%20de%20uso.md"`,          // ruta con tilde y espacios (escapada)
		`href="/doc/reader/docs/gu%C3%ADa%20de%20uso.md">guía</a>`, // destino entre <> con espacios
		`href="../fuera.md"`,              // sale de la Fuente: no se puede enlazar, queda como está
		`href="https://example.com/a.md"`, // externo: intacto
		`href="#propio"`,                  // ancla de la propia página: intacta
		`src="img/logo.png"`,              // no es un .md: intacto
	} {
		if !strings.Contains(d.HTML, want) {
			t.Errorf("falta %s\nHTML:\n%s", want, d.HTML)
		}
	}
	// Tres formas de escribir el enlace a la guía ("docs/...", "/docs/..." desde la raíz de la Fuente y <...> con espacios).
	if n := strings.Count(d.HTML, `href="/doc/reader/docs/gu%C3%ADa%20de%20uso.md"`); n != 3 {
		t.Errorf("links to the guide = %d, want 3", n)
	}

	guide, _ := lib.Doc(context.Background(), "reader", "docs/guía de uso.md")
	if !strings.Contains(guide.HTML, `href="/doc/reader/README.md"`) {
		t.Errorf("'../README.md' from docs/ should resolve to README.md:\n%s", guide.HTML)
	}
}

func TestDocDoesNotRenderRawHTMLOrScriptLinks(t *testing.T) {
	lib := openFixture(t, "reader")

	d, _ := lib.Doc(context.Background(), "reader", "unsafe.md")

	for _, bad := range []string{"<script", "alert(", "javascript:"} {
		if strings.Contains(d.HTML, bad) {
			t.Errorf("the HTML contains %q:\n%s", bad, d.HTML)
		}
	}
}

func TestDocOfAMissingDocumentIsNotFound(t *testing.T) {
	lib := openFixture(t, "reader")

	for _, c := range [][2]string{{"reader", "no-existe.md"}, {"otra", "README.md"}, {"reader", ""}} {
		_, err := lib.Doc(context.Background(), c[0], c[1])
		if !errors.Is(err, library.ErrNotFound) {
			t.Errorf("Doc(%q, %q) err = %v, want ErrNotFound", c[0], c[1], err)
		}
	}
}

// Cada ancla que guarda un Fragmento debe existir como id en el HTML del
// Documento, para poder saltar a la sección desde un resultado de búsqueda.
func TestChunkAnchorsExistAsHeadingIDsInTheRenderedDocument(t *testing.T) {
	lib := openFixture(t, "anchors")
	ctx := context.Background()

	for i := 1; i <= 9; i++ {
		word := fmt.Sprintf("kiwi%d", i)
		res, err := lib.Search(ctx, word)
		if err != nil || len(res) != 1 {
			t.Fatalf("Search(%s): %v, %d resultados", word, err, len(res))
		}
		doc, err := lib.Doc(ctx, res[0].Source, res[0].Path)
		if err != nil {
			t.Fatal(err)
		}
		if want := fmt.Sprintf(`id="%s"`, res[0].Anchor); !strings.Contains(doc.HTML, want) {
			t.Errorf("%s: the chunk anchor %q does not exist in the rendered HTML:\n%s", word, res[0].Anchor, doc.HTML)
		}
	}
}

func TestChunkAnchorsAreUniqueAndFollowTheGitHubScheme(t *testing.T) {
	lib := openFixture(t, "anchors")
	ctx := context.Background()

	want := map[string]string{
		"kiwi2": "uso",
		"kiwi3": "uso-1",
		"kiwi5": "uso-3", // el "#### Uso" intermedio también consume un número
		"kiwi9": "año-nuevo",
	}
	for word, anchor := range want {
		res, _ := lib.Search(ctx, word)
		if len(res) != 1 || res[0].Anchor != anchor {
			t.Errorf("%s: anchor=%v, want %q", word, res, anchor)
		}
	}
}
