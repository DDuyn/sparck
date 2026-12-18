package tests

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/dduyn/sparck/internal/library"
)

func TestPreviewSourceCountsMarkdownWithTheGivenPatterns(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"a.md", "sub/b.md", "drafts/c.md", "notes.txt", "node_modules/x/d.md"} {
		p := filepath.Join(dir, f)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("# t\n"), 0o644)
	}

	all := library.PreviewSource(dir, nil, nil)
	if !all.Exists || !all.IsDir || all.Markdown != 3 {
		t.Errorf("defaults: %+v, want existing dir with 3 .md (node_modules is excluded by default)", all)
	}
	filtered := library.PreviewSource(dir, nil, []string{"drafts/**"})
	if filtered.Markdown != 2 {
		t.Errorf("with exclude drafts/**: %d, want 2", filtered.Markdown)
	}
}

func TestPreviewSourceReportsMissingPathsAndFiles(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "f.md")
	os.WriteFile(file, []byte("x"), 0o644)

	if p := library.PreviewSource(filepath.Join(dir, "nope"), nil, nil); p.Exists || p.IsDir {
		t.Errorf("missing path: %+v", p)
	}
	if p := library.PreviewSource(file, nil, nil); !p.Exists || p.IsDir || p.Markdown != 0 {
		t.Errorf("a file is not a folder: %+v", p)
	}
}

func TestReconfigureErrorsCarryTheFailingSourceAndField(t *testing.T) {
	lib, dir := tempLibrary(t)
	base := lib.Config()
	cases := []struct {
		name    string
		sources []library.SourceConfig
		source  int
		field   string
		code    string
	}{
		{"missing path", []library.SourceConfig{{Name: "s", Path: dir}, {Name: "b", Path: filepath.Join(dir, "nope")}}, 1, "path", "not-a-directory"},
		{"duplicate name", []library.SourceConfig{{Name: "s", Path: dir}, {Name: "s", Path: dir}}, 1, "name", "duplicate"},
		{"slash in name", []library.SourceConfig{{Name: "a/b", Path: dir}}, 0, "name", "slash"},
		{"empty name", []library.SourceConfig{{Path: dir}}, 0, "name", "required"},
	}
	for _, c := range cases {
		cfg := base
		cfg.Sources = c.sources
		_, err := lib.Reconfigure(t.Context(), cfg)
		var fe *library.FieldError
		if !errors.As(err, &fe) {
			t.Errorf("%s: error %v is not a FieldError", c.name, err)
			continue
		}
		if fe.Source != c.source || fe.Field != c.field || fe.Code != c.code {
			t.Errorf("%s: got source %d field %q code %q", c.name, fe.Source, fe.Field, fe.Code)
		}
	}
}

func TestConfigReturnsTheCurrentConfigurationAfterReconfigure(t *testing.T) {
	lib, dir := tempLibrary(t)
	other := t.TempDir()
	cfg := lib.Config()
	cfg.Sources = append(cfg.Sources, library.SourceConfig{Name: "other", Path: other})
	if _, err := lib.Reconfigure(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}
	got := lib.Config()
	if len(got.Sources) != 2 || got.Sources[0].Path != dir || got.Sources[1].Name != "other" {
		t.Errorf("Config() = %+v", got.Sources)
	}
	got.Sources[0].Name = "mutated" // a copy: changing it must not affect the library
	if lib.Config().Sources[0].Name != "s" {
		t.Error("Config() must return a copy")
	}
}
