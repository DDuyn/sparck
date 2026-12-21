package tests

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dduyn/sparck/internal/library"
	"github.com/dduyn/sparck/internal/web"
)

// settingsEnv es una biblioteca sin Fuentes con su archivo de configuración en
// una carpeta temporal, servida por la web.
type settingsEnv struct {
	t       *testing.T
	lib     *library.Library
	cfgPath string
	creds   string
	h       http.Handler
}

func newSettingsEnv(t *testing.T, sources ...library.SourceConfig) *settingsEnv {
	t.Helper()
	base := t.TempDir()
	cfg := library.Config{Index: library.IndexConfig{Path: filepath.Join(base, "i.db")}, Sources: sources}
	creds := filepath.Join(base, "user", "credentials.json")
	lib, err := library.Open(cfg, library.WithCredentialsFile(creds))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lib.Close() })
	path := filepath.Join(base, "cfg", "sparck.yaml")
	h, err := web.New(lib, testAddr, web.WithConfigFile(library.ConfigFile{Path: path}))
	if err != nil {
		t.Fatal(err)
	}
	return &settingsEnv{t: t, lib: lib, cfgPath: path, creds: creds, h: h}
}

func (e *settingsEnv) do(method, target string, form url.Values, headers ...string) *httptest.ResponseRecorder {
	e.t.Helper()
	var req *http.Request
	if form != nil {
		req = httptest.NewRequest(method, target, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", "http://"+testAddr)
	} else {
		req = httptest.NewRequest(method, target, nil)
	}
	req.Host = testAddr
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

// docsDir crea una carpeta con documentos Markdown.
func docsDir(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "My Project")
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestHomeWithoutSourcesRedirectsToWelcome(t *testing.T) {
	rec := newSettingsEnv(t).do("GET", "/", nil)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/welcome" {
		t.Errorf("status %d, Location %q; want 303 to /welcome", rec.Code, rec.Header().Get("Location"))
	}
}

func TestHomeWithSourcesIsNotRedirectedAndWelcomeStepsAside(t *testing.T) {
	dir := docsDir(t, map[string]string{"a.md": "# A\n"})
	e := newSettingsEnv(t, library.SourceConfig{Name: "p", Path: dir})
	if rec := e.do("GET", "/", nil); rec.Code != http.StatusOK {
		t.Errorf("/ status = %d, want 200", rec.Code)
	}
	if rec := e.do("GET", "/welcome", nil); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/" {
		t.Errorf("/welcome with sources: %d %q, want 303 to /", rec.Code, rec.Header().Get("Location"))
	}
}

func TestWelcomeIsAFullPageOrAFragmentDependingOnHtmx(t *testing.T) {
	e := newSettingsEnv(t)
	full := e.do("GET", "/welcome", nil)
	mustContain(t, full.Body.String(), "<!doctype html>", `name="path"`, `hx-get="/settings/preview"`)
	part := e.do("GET", "/welcome", nil, "HX-Request", "true")
	mustContain(t, part.Body.String(), `name="path"`)
	mustNotContain(t, part.Body.String(), "<!doctype html>")
}

func TestPreviewTellsWhetherThePathExistsAndHowManyMarkdownFiles(t *testing.T) {
	dir := docsDir(t, map[string]string{"a.md": "# A\n", "b/c.md": "# C\n", "drafts/d.md": "# D\n", "n.txt": "x"})
	e := newSettingsEnv(t)
	q := func(v url.Values) string { return e.do("GET", "/settings/preview?"+v.Encode(), nil).Body.String() }

	mustContain(t, q(url.Values{"path": {dir}}), "3 documentos")
	mustContain(t, q(url.Values{"path": {dir}, "exclude": {"drafts/**"}}), "2 documentos")
	mustContain(t, q(url.Values{"path": {filepath.Join(dir, "nope")}}), "no existe")
	mustContain(t, q(url.Values{"path": {filepath.Join(dir, "a.md")}}), "no es una carpeta")
}

func TestPreviewSuggestsTheNameFromTheFolderOnlyWhenTheNameIsEmpty(t *testing.T) {
	dir := docsDir(t, map[string]string{"a.md": "# A\n"})
	e := newSettingsEnv(t)

	empty := e.do("GET", "/settings/preview?row=2&"+url.Values{"path": {dir}}.Encode(), nil).Body.String()
	mustContain(t, empty, `id="name-2"`, `value="My Project"`, `hx-swap-oob`)

	named := e.do("GET", "/settings/preview?row=2&"+url.Values{"path": {dir}, "name": {"mine"}}.Encode(), nil).Body.String()
	mustNotContain(t, named, `id="name-2"`)
}

func TestWelcomeSavesTheFirstSourceAndItsDocumentsAreSearchable(t *testing.T) {
	dir := docsDir(t, map[string]string{"guide.md": "# Guide\n\nzanzibar protocol\n"})
	e := newSettingsEnv(t)

	rec := e.do("POST", "/welcome", url.Values{"path": {dir}, "name": {""}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/welcome/embeddings" {
		t.Fatalf("status %d, Location %q; want 303 to /welcome/embeddings", rec.Code, rec.Header().Get("Location"))
	}
	if rec.Header().Get("HX-Trigger") == "" {
		t.Error("saving should tell the status indicator to refresh (HX-Trigger)")
	}
	cfg, err := library.LoadConfig(e.cfgPath)
	if err != nil {
		t.Fatalf("the YAML was not written: %v", err)
	}
	if len(cfg.Sources) != 1 || cfg.Sources[0].Name != "My Project" || cfg.Sources[0].Path != dir {
		t.Errorf("saved sources = %+v, want one named after the folder", cfg.Sources)
	}
	res, err := e.lib.Search(t.Context(), "zanzibar")
	if err != nil || len(res) != 1 {
		t.Errorf("search after saving: %v, %d results; want 1", err, len(res))
	}
}

func TestWelcomeShowsFieldErrorsInSpanishAndSavesNothing(t *testing.T) {
	e := newSettingsEnv(t)
	rec := e.do("POST", "/welcome", url.Values{"path": {"/no/such/folder"}, "name": {"x"}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", rec.Code)
	}
	mustContain(t, rec.Body.String(), "La carpeta no existe", `class="field-error"`)
	if _, err := os.Stat(e.cfgPath); err == nil {
		t.Error("an invalid configuration must not be written")
	}
}

func TestSettingsListsSourcesTheConfigFileAndTheCommentWarning(t *testing.T) {
	dir := docsDir(t, map[string]string{"a.md": "# A\n"})
	e := newSettingsEnv(t, library.SourceConfig{Name: "p", Path: dir, Exclude: []string{"drafts/**"}})
	mustContain(t, e.do("GET", "/settings", nil).Body.String(), `value="p"`, dir, "drafts/**", e.cfgPath)
	mustNotContain(t, e.do("GET", "/settings", nil).Body.String(), "comentarios")

	os.MkdirAll(filepath.Dir(e.cfgPath), 0o755)
	os.WriteFile(e.cfgPath, []byte("# my notes\nsources: []\n"), 0o644)
	mustContain(t, e.do("GET", "/settings", nil).Body.String(), "comentarios")
}

func TestSettingsAddsEditsAndRemovesSources(t *testing.T) {
	one := docsDir(t, map[string]string{"a.md": "# A\n\nalphaword\n", "drafts/x.md": "# X\n\ndraftword\n"})
	two := docsDir(t, map[string]string{"b.md": "# B\n\nbetaword\n"})
	e := newSettingsEnv(t, library.SourceConfig{Name: "one", Path: one})
	if _, err := e.lib.Index(t.Context()); err != nil {
		t.Fatal(err)
	}

	// add a second source and exclude the drafts of the first
	rec := e.do("POST", "/settings", url.Values{
		"name": {"one", "two"}, "path": {one, two},
		"include": {"**/*.md", ""}, "exclude": {"drafts/**", ""},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	mustContain(t, rec.Body.String(), "Guardado")
	if res, _ := e.lib.Search(t.Context(), "betaword"); len(res) != 1 {
		t.Errorf("betaword results = %d, want 1", len(res))
	}
	if res, _ := e.lib.Search(t.Context(), "draftword"); len(res) != 0 {
		t.Errorf("excluded drafts still searchable: %d", len(res))
	}

	// remove the first source
	rec = e.do("POST", "/settings", url.Values{
		"name": {"one", "two"}, "path": {one, two},
		"include": {"**/*.md", "**/*.md"}, "exclude": {"", ""}, "remove": {"0"},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("remove status = %d: %s", rec.Code, rec.Body.String())
	}
	if res, _ := e.lib.Search(t.Context(), "alphaword"); len(res) != 0 {
		t.Errorf("removed source still searchable: %d", len(res))
	}
	cfg, _ := library.LoadConfig(e.cfgPath)
	if len(cfg.Sources) != 1 || cfg.Sources[0].Name != "two" {
		t.Errorf("saved sources = %+v", cfg.Sources)
	}
}

func TestSettingsAddActionOnlyAddsABlankRowWithoutSaving(t *testing.T) {
	dir := docsDir(t, map[string]string{"a.md": "# A\n"})
	e := newSettingsEnv(t, library.SourceConfig{Name: "p", Path: dir})
	rec := e.do("POST", "/settings", url.Values{"name": {"p"}, "path": {dir}, "include": {""}, "exclude": {""}, "action": {"add"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	mustContain(t, rec.Body.String(), `id="name-1"`)
	if _, err := os.Stat(e.cfgPath); err == nil {
		t.Error("adding a blank row must not write the YAML")
	}
}

func TestSettingsErrorsAppearNextToTheFieldThatFails(t *testing.T) {
	dir := docsDir(t, map[string]string{"a.md": "# A\n"})
	e := newSettingsEnv(t)
	cases := []struct {
		name  string
		names []string
		paths []string
		want  string
	}{
		{"missing folder", []string{"a"}, []string{filepath.Join(dir, "nope")}, "La carpeta no existe"},
		{"duplicate name", []string{"a", "a"}, []string{dir, dir}, "Ya hay otra Fuente con este nombre"},
		{"slash in name", []string{"a/b"}, []string{dir}, "El nombre no puede contener «/»"},
		{"empty path", []string{"a"}, []string{""}, "Indica la carpeta"},
	}
	for _, c := range cases {
		inc, exc := make([]string, len(c.names)), make([]string, len(c.names))
		rec := e.do("POST", "/settings", url.Values{"name": c.names, "path": c.paths, "include": inc, "exclude": exc})
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: status = %d, want 422", c.name, rec.Code)
		}
		mustContain(t, rec.Body.String(), c.want)
	}
	if _, err := os.Stat(e.cfgPath); err == nil {
		t.Error("invalid submissions must not write the YAML")
	}
}

func TestSettingsIsAFullPageOrAFragmentDependingOnHtmx(t *testing.T) {
	e := newSettingsEnv(t)
	mustContain(t, e.do("GET", "/settings", nil).Body.String(), "<!doctype html>")
	mustNotContain(t, e.do("GET", "/settings", nil, "HX-Request", "true").Body.String(), "<!doctype html>")
}

func TestSettingsPostsAreProtectedAgainstForeignOrigins(t *testing.T) {
	e := newSettingsEnv(t)
	rec := e.do("POST", "/settings", url.Values{"name": {"a"}, "path": {"/"}}, "Origin", "http://evil.example")
	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", rec.Code)
	}
}

func TestEveryPageLinksToSettings(t *testing.T) {
	dir := docsDir(t, map[string]string{"a.md": "# A\n"})
	e := newSettingsEnv(t, library.SourceConfig{Name: "p", Path: dir})
	mustContain(t, e.do("GET", "/", nil).Body.String(), `href="/settings"`)
	mustContain(t, e.do("GET", "/welcome", nil).Body.String()+e.do("GET", "/settings", nil).Body.String(), `href="/settings"`)
}

func TestSettingsShowsEveryFieldErrorOfEverySourceAtOnce(t *testing.T) {
	good := docsDir(t, map[string]string{"a.md": "# A\n"})
	e := newSettingsEnv(t)
	rec := e.do("POST", "/settings", url.Values{
		"name": {"a/b", "dup", "dup"},
		"path": {"/no/such/folder", good, ""},
	})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", rec.Code)
	}
	body := rec.Body.String()
	mustContain(t, body,
		"El nombre no puede contener «/».",
		"La carpeta no existe o no es una carpeta.",
		"Ya hay otra Fuente con este nombre.",
		"Indica la carpeta.",
	)
	if n := strings.Count(body, `class="field-error"`); n != 4 {
		t.Errorf("field errors rendered = %d, want 4 (one per failing field)", n)
	}
	if _, err := os.Stat(e.cfgPath); err == nil {
		t.Error("an invalid configuration must not be written")
	}
}
