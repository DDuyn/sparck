package tests

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/DDuyn-ENC/library"
)

func TestSpecsGroupsTheArtifactsOfEachSpecByID(t *testing.T) {
	lib := openSpeckit(t)

	specs, err := lib.Specs(context.Background())
	if err != nil {
		t.Fatalf("Specs: %v", err)
	}

	if len(specs) != 2 {
		t.Fatalf("%d specs, want 2: %+v", len(specs), specs)
	}
	first, second := specs[0], specs[1]
	if first.Source != "kit" || first.ID != "001" || first.Slug != "login" || first.Title != "Spec de login" {
		t.Errorf("primera spec: %+v", first)
	}
	// Artefactos: primero spec, plan y tasks (orden de las reglas de Clasificación), luego el resto.
	var types, paths []string
	for _, d := range first.Docs {
		types = append(types, d.Type)
		paths = append(paths, d.Path)
	}
	wantTypes := []string{"spec", "plan", "tasks", "spec-artifact"}
	wantPaths := []string{
		"specs/001-login/spec.md", "specs/001-login/plan.md",
		"specs/001-login/tasks.md", "specs/001-login/research.md",
	}
	if !reflect.DeepEqual(types, wantTypes) || !reflect.DeepEqual(paths, wantPaths) {
		t.Errorf("artefactos de 001:\n types %v\n paths %v", types, paths)
	}
	if first.Docs[0].Title != "Spec de login" || first.Docs[1].Title != "Plan de login" {
		t.Errorf("títulos de los artefactos: %+v", first.Docs)
	}
	if second.ID != "002" || second.Slug != "facturacion-mensual" || second.Title != "Facturación mensual" || len(second.Docs) != 1 {
		t.Errorf("segunda spec: %+v", second)
	}
}

func TestSpecsAreSortedNumericallyByID(t *testing.T) {
	lib, dir := tempLibrary(t)
	for _, id := range []string{"100", "9", "10", "009x"} {
		writeFile(t, dir, fmt.Sprintf("specs/%s-algo/spec.md", id), "# Spec "+id+"\n\ntexto")
	}
	mustIndex(t, lib)

	specs, _ := lib.Specs(context.Background())

	var ids []string
	for _, s := range specs {
		ids = append(ids, s.ID)
	}
	// 9 < 10 < 100 (numérico, no alfabético); los ids no numéricos van después.
	if want := []string{"9", "10", "100"}; !reflect.DeepEqual(ids[:3], want) {
		t.Errorf("ids = %v, want que empiece por %v", ids, want)
	}
}

func TestTheSameSpecIDInTwoSourcesAreTwoSpecs(t *testing.T) {
	one, two := t.TempDir(), t.TempDir()
	writeFile(t, one, "specs/001-uno/spec.md", "# Uno\n\nx")
	writeFile(t, two, "specs/001-dos/spec.md", "# Dos\n\nx")
	lib, err := library.Open(library.Config{
		Index:   library.IndexConfig{Path: filepath.Join(t.TempDir(), "i.db")},
		Sources: []library.SourceConfig{{Name: "b", Path: one}, {Name: "a", Path: two}},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	mustIndex(t, lib)

	specs, _ := lib.Specs(context.Background())

	if len(specs) != 2 || specs[0].Source != "b" || specs[1].Source != "a" { // orden de la configuración
		t.Errorf("specs = %+v", specs)
	}
}

func TestLibrariesWithoutSpecsHaveNone(t *testing.T) {
	lib := openFixture(t, "reader") // solo tiene una spec: specs/001-login
	specs, _ := lib.Specs(context.Background())
	if len(specs) != 1 || specs[0].ID != "001" {
		t.Errorf("reader: %+v", specs)
	}

	empty, _ := tempLibrary(t)
	if specs, err := empty.Specs(context.Background()); err != nil || len(specs) != 0 {
		t.Errorf("biblioteca vacía: %v %v", specs, err)
	}
}

func TestOverviewCountsDocumentsBySourceAndType(t *testing.T) {
	lib := openSpeckit(t)

	ov, err := lib.Overview(context.Background())
	if err != nil {
		t.Fatalf("Overview: %v", err)
	}

	if len(ov.Sources) != 1 || ov.Sources[0].Name != "kit" || ov.Sources[0].Docs != 9 {
		t.Fatalf("sources = %+v", ov.Sources)
	}
	got := map[string]int{}
	var order []string
	for _, tc := range ov.Sources[0].Types {
		got[tc.Type] = tc.Count
		order = append(order, tc.Type)
	}
	want := map[string]int{"constitution": 1, "spec": 2, "plan": 1, "tasks": 1, "spec-artifact": 1, "skill": 2, "doc": 1}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("contadores = %v, want %v", got, want)
	}
	// En el orden de las reglas de Clasificación.
	if wantOrder := []string{"constitution", "spec", "plan", "tasks", "spec-artifact", "skill", "doc"}; !reflect.DeepEqual(order, wantOrder) {
		t.Errorf("orden = %v, want %v", order, wantOrder)
	}
}

func TestOverviewListsConfiguredSourcesEvenWhenEmpty(t *testing.T) {
	full, empty := t.TempDir(), t.TempDir()
	writeFile(t, full, "a.md", "# A\n\nx")
	lib, err := library.Open(library.Config{
		Index:   library.IndexConfig{Path: filepath.Join(t.TempDir(), "i.db")},
		Sources: []library.SourceConfig{{Name: "vacia", Path: empty}, {Name: "llena", Path: full}},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	mustIndex(t, lib)

	ov, _ := lib.Overview(context.Background())

	if len(ov.Sources) != 2 || ov.Sources[0].Name != "vacia" || ov.Sources[0].Docs != 0 || ov.Sources[1].Docs != 1 {
		t.Errorf("sources = %+v", ov.Sources)
	}
}

func TestOverviewRecentDocumentsAreTheLatestModifiedFirst(t *testing.T) {
	lib, dir := tempLibrary(t)
	times := map[string]time.Time{
		"viejo.md": time.Date(2024, 1, 1, 10, 0, 0, 0, time.UTC),
		"nuevo.md": time.Date(2024, 3, 1, 10, 0, 0, 0, time.UTC),
		"medio.md": time.Date(2024, 2, 1, 10, 0, 0, 0, time.UTC),
	}
	for name, mt := range times {
		writeFile(t, dir, name, "# "+name+"\n\ntexto")
		if err := os.Chtimes(filepath.Join(dir, name), mt, mt); err != nil {
			t.Fatal(err)
		}
	}
	mustIndex(t, lib)

	ov, _ := lib.Overview(context.Background())

	var got []string
	for _, r := range ov.Recent {
		got = append(got, r.Path)
	}
	if want := []string{"nuevo.md", "medio.md", "viejo.md"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("recientes = %v, want %v", got, want)
	}
	if !ov.Recent[0].ModTime.Equal(times["nuevo.md"]) || ov.Recent[0].Title != "nuevo.md" {
		t.Errorf("Recent[0] = %+v", ov.Recent[0])
	}
}

func TestOverviewShowsAtMostTenRecentDocuments(t *testing.T) {
	lib, dir := tempLibrary(t)
	for i := 0; i < 14; i++ {
		writeFile(t, dir, fmt.Sprintf("d%02d.md", i), "# D\n\nx")
	}
	mustIndex(t, lib)

	ov, _ := lib.Overview(context.Background())

	if len(ov.Recent) != 10 {
		t.Errorf("recientes = %d, want 10", len(ov.Recent))
	}
}
