package tests

import (
	"net/http"
	"path/filepath"
	"testing"

	"github.com/dduyn/sparck/internal/library"
)

func TestHomeWithoutSourcesShowsAProvisionalNotice(t *testing.T) {
	lib, err := library.Open(library.Config{Index: library.IndexConfig{Path: filepath.Join(t.TempDir(), "i.db")}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lib.Close() })

	rec := serve(t, lib)("GET", "/")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	mustContain(t, rec.Body.String(), "no hay carpetas configuradas")
	mustNotContain(t, rec.Body.String(), "sparck index")
}

func TestStatusIdentifiesTheServerAsSparck(t *testing.T) {
	rec := serve(t, openBasic(t))("GET", "/status")

	if rec.Header().Get("X-Sparck") == "" {
		t.Error("/status should carry X-Sparck so a second instance can recognise it")
	}
}
