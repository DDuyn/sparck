package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/dduyn/sparck/internal/library"
)

// saveKeyWhileServing runs serve with a fake Serve that saves a credential and
// returns the exit code.
func saveKeyWhileServing(e *env, args ...string) int {
	e.Serve = func(ctx context.Context, lib *library.Library, addr string) error {
		return lib.SaveCredential("openai", "sk-test-1234")
	}
	return e.run(append(args, "serve"))
}

func TestCredentialsGoToTheInjectedUserDir(t *testing.T) {
	e, _, _ := testEnv(t)

	if code := saveKeyWhileServing(e); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}

	if _, err := os.Stat(filepath.Join(e.UserDir, "credentials.json")); err != nil {
		t.Errorf("credentials.json should be in the injected user dir: %v", err)
	}
}

func TestCredentialsStayInTheUserDirWhenConfigPointsElsewhere(t *testing.T) {
	e, _, _ := testEnv(t)
	cfgDir := t.TempDir()

	if code := saveKeyWhileServing(e, "-config", filepath.Join(cfgDir, "sparck.yaml")); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}

	if _, err := os.Stat(filepath.Join(e.UserDir, "credentials.json")); err != nil {
		t.Errorf("credentials.json should be in the user dir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cfgDir, "credentials.json")); err == nil {
		t.Error("credentials.json must not be next to the -config YAML")
	}
}

func TestDefaultYAMLAndCredentialsShareTheUserDir(t *testing.T) {
	e, _, _ := testEnv(t)
	_, file, err := library.FindConfig(library.ConfigSearch{WorkDir: e.WorkDir, UserDir: e.UserDir})
	if err != nil {
		t.Fatal(err)
	}

	if code := saveKeyWhileServing(e); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}

	dir := filepath.Dir(file.Path)
	if dir != e.UserDir {
		t.Fatalf("default YAML dir = %s, want %s", dir, e.UserDir)
	}
	if _, err := os.Stat(filepath.Join(dir, "credentials.json")); err != nil {
		t.Errorf("credentials.json should sit next to the default YAML: %v", err)
	}
}
