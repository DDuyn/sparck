package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/dduyn/sparck/internal/library"
	"github.com/dduyn/sparck/internal/version"
)

func testEnv(t *testing.T) (*env, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	e := &env{WorkDir: t.TempDir(), UserDir: t.TempDir(), Stdout: &stdout, Stderr: &stderr}
	return e, &stdout, &stderr
}

func TestIndexAndSearchWithoutSourcesExitWithOnePointingToServe(t *testing.T) {
	for _, args := range [][]string{{"index"}, {"search", "algo"}} {
		e, _, stderr := testEnv(t)

		code := e.run(args)

		if code != 1 {
			t.Errorf("%v: exit code = %d, want 1", args, code)
		}
		if !strings.Contains(stderr.String(), "sparck serve") {
			t.Errorf("%v: stderr = %q, should point to `sparck serve`", args, stderr)
		}
	}
}

func TestNoSubcommandRunsServe(t *testing.T) {
	e, _, _ := testEnv(t)
	served := false
	e.Serve = func(ctx context.Context, lib *library.Library, addr string) error {
		served = true
		return nil
	}

	code := e.run(nil)

	if code != 0 || !served {
		t.Fatalf("code = %d, served = %v, want 0 and true", code, served)
	}
}

func TestConfigFlagWithANewPathBehavesLikeNoConfigAtAll(t *testing.T) {
	e, _, stderr := testEnv(t)

	code := e.run([]string{"-config", e.WorkDir + "/fresh/sparck.yaml", "index"})

	if code != 1 || !strings.Contains(stderr.String(), "sparck serve") {
		t.Fatalf("code = %d, stderr = %q, want 1 pointing to `sparck serve`", code, stderr)
	}
}

func TestServeWithANewConfigPathSaysWhereItWillBeSaved(t *testing.T) {
	e, _, stderr := testEnv(t)
	path := e.WorkDir + "/fresh/sparck.yaml"
	e.Serve = func(ctx context.Context, lib *library.Library, addr string) error { return nil }

	code := e.run([]string{"-config", path, "serve"})

	if code != 0 {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	if got := stderr.String(); !strings.Contains(got, "configuración nueva") || !strings.Contains(got, path) {
		t.Errorf("stderr = %q, want a notice of a new configuration at %s", got, path)
	}
}

func TestVersionFlagPrintsTheInjectedVersionAndExitsZero(t *testing.T) {
	old := version.Version
	version.Version = "v1.2.3"
	t.Cleanup(func() { version.Version = old })
	e, stdout, _ := testEnv(t)

	code := e.run([]string{"-version"})

	if code != 0 || strings.TrimSpace(stdout.String()) != "sparck v1.2.3" {
		t.Fatalf("code = %d, stdout = %q", code, stdout)
	}
}
