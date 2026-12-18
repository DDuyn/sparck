package tests

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/DDuyn-ENC/library/internal/library"
)

func TestDefaultClassificationAssignsTypeAndSpecID(t *testing.T) {
	got := byPath(t, openSpeckit(t))

	want := []struct{ path, typ, specID, specSlug string }{
		{"constitution.md", "constitution", "", ""},
		{"specs/001-login/spec.md", "spec", "001", "login"},
		{"specs/001-login/plan.md", "plan", "001", "login"},
		{"specs/001-login/tasks.md", "tasks", "001", "login"},
		{"specs/001-login/research.md", "spec-artifact", "001", "login"},
		{"specs/002-facturacion-mensual/spec.md", "spec", "002", "facturacion-mensual"},
		{"skills/deploy/SKILL.md", "skill", "", ""},
		{"skills/deploy/references/notes.md", "skill", "", ""},
		{"docs/guide.md", "doc", "", ""},
	}
	if len(got) != len(want) {
		t.Fatalf("%d resultados, want %d: %v", len(got), len(want), got)
	}
	for _, w := range want {
		r, ok := got[w.path]
		if !ok {
			t.Errorf("falta %s", w.path)
			continue
		}
		if r.Type != w.typ || r.SpecID != w.specID || r.SpecSlug != w.specSlug {
			t.Errorf("%s: type=%q specID=%q slug=%q, want %q %q %q",
				w.path, r.Type, r.SpecID, r.SpecSlug, w.typ, w.specID, w.specSlug)
		}
	}
}

func TestTitleComesFromFrontmatterThenFirstH1ThenFileName(t *testing.T) {
	got := byPath(t, openSpeckit(t))

	cases := map[string]string{
		"specs/002-facturacion-mensual/spec.md": "Facturación mensual", // frontmatter gana al H1
		"specs/001-login/spec.md":               "Spec de login",       // primer H1
		"docs/guide.md":                         "Guía real",           // el # dentro de un bloque de código no cuenta
		"skills/deploy/references/notes.md":     "notes",               // sin título: nombre del archivo
	}
	for path, want := range cases {
		if title := got[path].Title; title != want {
			t.Errorf("%s: title = %q, want %q", path, title, want)
		}
	}
}

func TestFrontmatterIsStoredWithTheDocument(t *testing.T) {
	got := byPath(t, openSpeckit(t))

	fm := got["specs/002-facturacion-mensual/spec.md"].Frontmatter
	if fm["status"] != "draft" {
		t.Errorf("frontmatter = %v, want status=draft", fm)
	}
	if tags, _ := fm["tags"].([]any); len(tags) != 2 || tags[0] != "billing" {
		t.Errorf("tags = %v, want [billing mensual]", fm["tags"])
	}
	if fm := got["docs/guide.md"].Frontmatter; len(fm) != 0 {
		t.Errorf("without frontmatter: %v", fm)
	}
}

func TestCustomClassificationRulesReplaceDefaultsAndFirstMatchWins(t *testing.T) {
	got := byPath(t, openSpeckit(t, withRules(
		library.ClassifyRule{Pattern: "specs/001-login/spec.md", Type: "login-spec"},
		library.ClassifyRule{Pattern: "specs/**", Type: "anything-in-specs"},
	)))

	cases := map[string]string{
		"specs/001-login/spec.md": "login-spec",        // la primera regla gana
		"specs/001-login/plan.md": "anything-in-specs", // la segunda
		"constitution.md":         "doc",               // sin regla: "doc"
		"skills/deploy/SKILL.md":  "doc",               // los defaults ya no aplican
		"docs/guide.md":           "doc",
	}
	for path, want := range cases {
		if typ := got[path].Type; typ != want {
			t.Errorf("%s: type = %q, want %q", path, typ, want)
		}
	}
	// El id de spec se extrae de la ruta, con o sin reglas propias.
	if got["specs/001-login/plan.md"].SpecID != "001" {
		t.Errorf("specID = %q, want 001", got["specs/001-login/plan.md"].SpecID)
	}
}

func TestOpenRejectsInvalidClassificationRules(t *testing.T) {
	src, _ := filepath.Abs(filepath.Join("testdata", "speckit"))
	for name, rule := range map[string]library.ClassifyRule{
		"sin patrón": {Type: "x"},
		"sin tipo":   {Pattern: "**/*.md"},
		"glob roto":  {Pattern: "[", Type: "x"},
	} {
		t.Run(name, func(t *testing.T) {
			lib, err := library.Open(library.Config{
				Index:    library.IndexConfig{Path: filepath.Join(t.TempDir(), "i.db")},
				Sources:  []library.SourceConfig{{Name: "kit", Path: src}},
				Classify: []library.ClassifyRule{rule},
			})
			if err == nil {
				lib.Close()
				t.Fatal("wanted an error")
			}
		})
	}
}

func TestEditingClassificationRulesReclassifiesUnchangedDocuments(t *testing.T) {
	src, _ := filepath.Abs(filepath.Join("testdata", "speckit"))
	cfg := library.Config{
		Index:   library.IndexConfig{Path: filepath.Join(t.TempDir(), "i.db")},
		Sources: []library.SourceConfig{{Name: "kit", Path: src}},
	}
	open := func() *library.Library {
		lib, err := library.Open(cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { lib.Close() })
		return lib
	}

	first := open()
	mustIndex(t, first)
	first.Close()

	cfg.Classify = []library.ClassifyRule{{Pattern: "docs/**", Type: "manual"}}
	second := open()
	rep := mustIndex(t, second)

	if rep.Modified == 0 {
		t.Fatalf("report = %+v: documents whose type changes should be reprocessed", rep)
	}
	if typ := byPath(t, second)["docs/guide.md"].Type; typ != "manual" {
		t.Errorf("docs/guide.md type = %q, want manual", typ)
	}
	if rep := mustIndex(t, second); rep.Modified != 0 || rep.Added != 0 {
		t.Errorf("second run = %+v, want everything unchanged", rep)
	}
}

func TestLoadConfigReadsClassificationRulesFromYAML(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "library.yaml")
	yaml := "sources:\n  - name: a\n    path: .\nclassify:\n  - pattern: \"**/*.md\"\n    type: nota\n"
	if err := os.WriteFile(cfgPath, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := library.LoadConfig(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Classify) != 1 || cfg.Classify[0].Type != "nota" || cfg.Classify[0].Pattern != "**/*.md" {
		t.Fatalf("classify = %+v", cfg.Classify)
	}
}
