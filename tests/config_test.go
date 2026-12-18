package tests

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DDuyn-ENC/library"
)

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
		{"nombre con barra (rompería las URLs)", []library.SourceConfig{{Name: "a/b", Path: src}}, "/"},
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
