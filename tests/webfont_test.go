package tests

import (
	"os"
	"strings"
	"testing"
)

func TestSerifFontAndFaviconAreServedFromEmbeddedAssetsWithTheirMIMEType(t *testing.T) {
	get := readerServer(t)

	cases := map[string]string{
		"/static/fonts/source-serif-4-normal.woff2": "font/woff2",
		"/static/fonts/source-serif-4-italic.woff2": "font/woff2",
		"/static/favicon.svg":                       "image/svg+xml",
	}
	for path, wantType := range cases {
		rec := get("GET", path)
		if rec.Code != 200 {
			t.Errorf("%s: status = %d", path, rec.Code)
			continue
		}
		if ct := rec.Header().Get("Content-Type"); ct != wantType {
			t.Errorf("%s: Content-Type = %q, want %q", path, ct, wantType)
		}
		if rec.Body.Len() == 0 {
			t.Errorf("%s: empty body", path)
		}
	}
}

func TestPagesLinkTheFaviconAndTheStylesheetDeclaresTheEmbeddedFont(t *testing.T) {
	get := readerServer(t)

	mustContain(t, get("GET", "/").Body.String(), `<link rel="icon" type="image/svg+xml" href="/static/favicon.svg">`)
	mustContain(t, get("GET", "/static/app.css").Body.String(),
		"@font-face", `/static/fonts/source-serif-4-normal.woff2`, `/static/fonts/source-serif-4-italic.woff2`, "font-style: italic")
}

func TestFontLicenseIsRecordedInTheRepo(t *testing.T) {
	b, err := os.ReadFile("../internal/web/static/fonts/OFL.txt")
	if err != nil {
		t.Fatalf("font license missing: %v", err)
	}
	if !strings.Contains(string(b), "SIL OPEN FONT LICENSE Version 1.1") {
		t.Errorf("OFL.txt does not look like the SIL OFL 1.1 text")
	}
}
