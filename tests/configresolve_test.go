package tests

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dduyn/sparck/internal/library"
)

const oneSourceYAML = "sources:\n  - name: a\n    path: .\n"

func writeConfig(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "sparck.yaml")
	if err := os.WriteFile(p, []byte(oneSourceYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestFindConfigPrefersExplicitThenWorkDirThenUserDir(t *testing.T) {
	root := t.TempDir()
	explicit := writeConfig(t, filepath.Join(root, "explicit"))
	work := writeConfig(t, filepath.Join(root, "work"))
	user := writeConfig(t, filepath.Join(root, "user"))

	cases := []struct {
		name   string
		search library.ConfigSearch
		want   string
	}{
		{"explicit wins", library.ConfigSearch{Explicit: explicit, WorkDir: filepath.Dir(work), UserDir: filepath.Dir(user)}, explicit},
		{"work dir beats user dir", library.ConfigSearch{WorkDir: filepath.Dir(work), UserDir: filepath.Dir(user)}, work},
		{"user dir as last resort", library.ConfigSearch{WorkDir: filepath.Join(root, "empty"), UserDir: filepath.Dir(user)}, user},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, file, err := library.FindConfig(tc.search)
			if err != nil {
				t.Fatalf("FindConfig: %v", err)
			}
			if file.Path != tc.want || !file.Exists {
				t.Errorf("file = %+v, want existing %q", file, tc.want)
			}
			if len(cfg.Sources) != 1 {
				t.Errorf("sources = %+v, want the one from %s", cfg.Sources, tc.want)
			}
		})
	}
}

func TestFindConfigWithoutAnyFileUsesDefaultsInTheUserDir(t *testing.T) {
	root := t.TempDir()
	userDir := filepath.Join(root, "user")

	cfg, file, err := library.FindConfig(library.ConfigSearch{WorkDir: filepath.Join(root, "work"), UserDir: userDir})
	if err != nil {
		t.Fatalf("FindConfig: %v", err)
	}

	if want := filepath.Join(userDir, "sparck.yaml"); file.Path != want || file.Exists {
		t.Errorf("file = %+v, want non-existing %q (where it will be created)", file, want)
	}
	if len(cfg.Sources) != 0 {
		t.Errorf("sources = %+v, want none", cfg.Sources)
	}
	if cfg.Server.Addr != "127.0.0.1:7777" {
		t.Errorf("addr = %q, want the default", cfg.Server.Addr)
	}
	if want := filepath.Join(userDir, ".sparck", "index.db"); cfg.Index.Path != want {
		t.Errorf("index path = %q, want %q", cfg.Index.Path, want)
	}
}

func TestFindConfigWithMissingExplicitFileStartsFreshBesideIt(t *testing.T) {
	root := t.TempDir()
	explicit := filepath.Join(root, "fresh", "sparck.yaml")

	cfg, file, err := library.FindConfig(library.ConfigSearch{Explicit: explicit, WorkDir: filepath.Join(root, "work"), UserDir: filepath.Join(root, "user")})
	if err != nil {
		t.Fatalf("FindConfig: %v", err)
	}

	if file.Path != explicit || file.Exists {
		t.Errorf("file = %+v, want non-existing %q (where it will be created)", file, explicit)
	}
	if len(cfg.Sources) != 0 {
		t.Errorf("sources = %+v, want none", cfg.Sources)
	}
	if want := filepath.Join(root, "fresh", ".sparck", "index.db"); cfg.Index.Path != want {
		t.Errorf("index path = %q, want %q", cfg.Index.Path, want)
	}
}

func TestFindConfigStillFailsOnAnInvalidExplicitFile(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "bad.yaml")
	if err := os.WriteFile(bad, []byte("sources: [unclosed"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, _, err := library.FindConfig(library.ConfigSearch{Explicit: bad}); err == nil {
		t.Fatal("wanted an error for an invalid explicit config")
	}
}

func TestOpenAndIndexWorkWithZeroSources(t *testing.T) {
	lib, err := library.Open(library.Config{Index: library.IndexConfig{Path: filepath.Join(t.TempDir(), "i.db")}})
	if err != nil {
		t.Fatalf("Open with zero sources: %v", err)
	}
	defer lib.Close()

	rep := mustIndex(t, lib)

	if rep.Added+rep.Modified+rep.Deleted+rep.Unchanged != 0 {
		t.Errorf("report = %+v, want empty", rep)
	}
}
