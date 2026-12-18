package tests

import (
	"context"
	"sort"
	"strings"
	"testing"

	"github.com/DDuyn-ENC/library/internal/library"
)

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
			t.Fatalf("Search(%q) = %v, want empty", q, paths(got))
		}
	}
}

func TestSearchFiltersBySourceTypeAndSpec(t *testing.T) {
	lib := openSpeckit(t)

	paths := func(filters ...library.Filter) []string {
		var out []string
		for p := range byPath(t, lib, filters...) {
			out = append(out, p)
		}
		sort.Strings(out)
		return out
	}
	eq := func(got []string, want ...string) {
		t.Helper()
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("got %v, want %v", got, want)
		}
	}

	eq(paths(library.OfType("constitution")), "constitution.md")
	eq(paths(library.Spec("001"), library.OfType("plan")), "specs/001-login/plan.md")
	eq(paths(library.Spec("002")), "specs/002-facturacion-mensual/spec.md")
	if n := len(paths(library.Spec("001"))); n != 4 {
		t.Errorf("spec 001 tiene %d documentos, want 4", n)
	}
	if n := len(paths(library.Source("kit"))); n != 9 {
		t.Errorf("fuente kit: %d, want 9", n)
	}
	eq(paths(library.Source("otra")))
	eq(paths(library.OfType("no-existe")))
}
