package tests

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dduyn/sparck/internal/library"
	"github.com/dduyn/sparck/internal/web"
)

// fakePicker is a folder picker that returns a canned folder and records the
// folder it was asked to start in.
type fakePicker struct {
	available bool
	choice    string
	initials  []string
}

func (f *fakePicker) Available() bool { return f.available }

func (f *fakePicker) Pick(_ context.Context, initial string) (string, bool, error) {
	f.initials = append(f.initials, initial)
	return f.choice, f.choice != "", nil
}

const (
	localAddr  = "127.0.0.1:54321"
	remoteAddr = "192.168.1.20:54321"
)

// pickerEnv serves an empty library with the given picker.
func pickerEnv(t *testing.T, picker web.FolderPicker, sources ...library.SourceConfig) *settingsEnv {
	t.Helper()
	base := t.TempDir()
	lib, err := library.Open(library.Config{Index: library.IndexConfig{Path: filepath.Join(base, "i.db")}, Sources: sources})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lib.Close() })
	h, err := web.New(lib, testAddr, web.WithFolderPicker(picker), web.WithConfigFile(library.ConfigFile{Path: filepath.Join(base, "sparck.yaml")}))
	if err != nil {
		t.Fatal(err)
	}
	return &settingsEnv{t: t, lib: lib, h: h}
}

// doFrom sends the request as coming from remote.
func (e *settingsEnv) doFrom(remote, method, target string, form url.Values, headers ...string) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(form.Encode()))
	req.RemoteAddr = remote
	req.Host = testAddr
	if method == "POST" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", "http://"+testAddr)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

const pickButton = `hx-post="/settings/pick-folder"`

func TestPickFolderButtonShowsOnlyWithAPickerAndALocalRequest(t *testing.T) {
	existing := docsDir(t, map[string]string{"a.md": "# A\n"})
	cases := []struct {
		name   string
		picker web.FolderPicker
		remote string
		want   bool
	}{
		{"picker and local request", &fakePicker{available: true}, localAddr, true},
		{"picker and IPv6 loopback", &fakePicker{available: true}, "[::1]:54321", true},
		{"no picker configured", nil, localAddr, false},
		{"picker unavailable", &fakePicker{available: false}, localAddr, false},
		{"request from the network", &fakePicker{available: true}, remoteAddr, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := pickerEnv(t, c.picker, library.SourceConfig{Name: "p", Path: existing})
			for _, page := range []string{"/settings", "/welcome"} {
				if page == "/welcome" {
					e = pickerEnv(t, c.picker)
				}
				body := e.doFrom(c.remote, "GET", page, nil).Body.String()
				if got := strings.Contains(body, pickButton); got != c.want {
					t.Errorf("%s: button present = %v, want %v", page, got, c.want)
				}
			}
		})
	}
}

func TestPickFolderButtonAlsoShowsInRowsAddedWithAddFolder(t *testing.T) {
	e := pickerEnv(t, &fakePicker{available: true})
	rec := e.doFrom(localAddr, "POST", "/settings", url.Values{"action": {"add"}, "path": {"/some/dir"}, "name": {"some"}})
	if n := strings.Count(rec.Body.String(), pickButton); n != 2 {
		t.Errorf("buttons = %d, want one per row (2)", n)
	}
}

func TestPickFolderFillsTheFieldWithValidationAndProposedName(t *testing.T) {
	dir := docsDir(t, map[string]string{"a.md": "# A\n", "b.md": "# B\n"})
	fp := &fakePicker{available: true, choice: dir}
	e := pickerEnv(t, fp)

	rec := e.doFrom(localAddr, "POST", "/settings/pick-folder", url.Values{"row": {"3"}, "path": {""}, "name": {""}})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	body := rec.Body.String()
	mustContain(t, body, `id="path-3"`, `value="`+dir+`"`, "Carpeta encontrada · 2 documentos", `id="preview-3"`, `id="name-3"`, `value="My Project"`)

	// A name that was already typed is left alone.
	rec = e.doFrom(localAddr, "POST", "/settings/pick-folder", url.Values{"row": {"0"}, "path": {""}, "name": {"mine"}})
	mustNotContain(t, rec.Body.String(), `id="name-0"`)
}

func TestPickFolderStartsInTheFieldFolderIfItExistsElseInHome(t *testing.T) {
	dir := docsDir(t, map[string]string{"a.md": "# A\n"})
	file := filepath.Join(dir, "a.md")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory")
	}
	cases := []struct{ name, path, want string }{
		{"existing folder", dir, dir},
		{"empty field", "", home},
		{"missing path", filepath.Join(dir, "nope"), home},
		{"a file", file, home},
	}
	for _, c := range cases {
		fp := &fakePicker{available: true, choice: dir}
		e := pickerEnv(t, fp)
		e.doFrom(localAddr, "POST", "/settings/pick-folder", url.Values{"row": {"0"}, "path": {c.path}})
		if len(fp.initials) != 1 || fp.initials[0] != c.want {
			t.Errorf("%s: initial folders %v, want [%s]", c.name, fp.initials, c.want)
		}
	}
}

func TestPickFolderEndpointRefusesWithoutPickerOrLocalRequestAndForeignOrigin(t *testing.T) {
	form := url.Values{"row": {"0"}}
	if rec := pickerEnv(t, nil).doFrom(localAddr, "POST", "/settings/pick-folder", form); rec.Code != http.StatusNotFound {
		t.Errorf("no picker: status %d, want 404", rec.Code)
	}
	if rec := pickerEnv(t, &fakePicker{available: false}).doFrom(localAddr, "POST", "/settings/pick-folder", form); rec.Code != http.StatusNotFound {
		t.Errorf("unavailable picker: status %d, want 404", rec.Code)
	}
	fp := &fakePicker{available: true, choice: t.TempDir()}
	e := pickerEnv(t, fp)
	if rec := e.doFrom(remoteAddr, "POST", "/settings/pick-folder", form); rec.Code != http.StatusNotFound {
		t.Errorf("non-local request: status %d, want 404", rec.Code)
	}
	if rec := e.doFrom(localAddr, "POST", "/settings/pick-folder", form, "Origin", "http://evil.example"); rec.Code != http.StatusForbidden {
		t.Errorf("foreign Origin: status %d, want 403", rec.Code)
	}
	if len(fp.initials) != 0 {
		t.Errorf("the picker was opened %d times by refused requests", len(fp.initials))
	}
}

func TestPickFolderCancelAnswers204AndChangesNothing(t *testing.T) {
	e := pickerEnv(t, &fakePicker{available: true})
	rec := e.doFrom(localAddr, "POST", "/settings/pick-folder", url.Values{"row": {"0"}, "path": {"/keep"}, "name": {"keep"}})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status %d, want 204", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("cancel body = %q, want empty", rec.Body)
	}
}

// blockingPicker blocks in Pick until released or its context is cancelled.
type blockingPicker struct {
	entered chan struct{}
	release chan struct{}
	ctxDone chan struct{}
}

func newBlockingPicker() *blockingPicker {
	return &blockingPicker{entered: make(chan struct{}, 4), release: make(chan struct{}), ctxDone: make(chan struct{}, 4)}
}

func (b *blockingPicker) Available() bool { return true }

func (b *blockingPicker) Pick(ctx context.Context, _ string) (string, bool, error) {
	b.entered <- struct{}{}
	select {
	case <-ctx.Done():
		b.ctxDone <- struct{}{}
		return "", false, ctx.Err()
	case <-b.release:
		return "", false, nil
	}
}

type failingPicker struct{ err error }

func (f failingPicker) Available() bool { return true }
func (f failingPicker) Pick(context.Context, string) (string, bool, error) {
	return "", false, f.err
}

func TestPickFolderFailureShowsNoticeAndNeverLeaksTheError(t *testing.T) {
	e := pickerEnv(t, failingPicker{err: errors.New("secret osascript detail")})
	rec := e.doFrom(localAddr, "POST", "/settings/pick-folder", url.Values{"row": {"2"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200 so the notice is swapped in", rec.Code)
	}
	body := rec.Body.String()
	mustContain(t, body, `id="preview-2"`, "preview-warn", "No se pudo abrir el selector; escribe la ruta")
	mustNotContain(t, body, "secret osascript detail")
}

func TestPickFolderAllowsOnlyOneOpenDialog(t *testing.T) {
	bp := newBlockingPicker()
	e := pickerEnv(t, bp)
	done := make(chan *httptest.ResponseRecorder)
	go func() { done <- e.doFrom(localAddr, "POST", "/settings/pick-folder", url.Values{"row": {"0"}}) }()
	<-bp.entered

	rec := e.doFrom(localAddr, "POST", "/settings/pick-folder", url.Values{"row": {"1"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("second click: status %d, want 200", rec.Code)
	}
	mustContain(t, rec.Body.String(), `id="preview-1"`, "Ya hay un selector abierto")
	select {
	case <-bp.entered:
		t.Fatal("a second dialog was opened")
	default:
	}

	close(bp.release)
	<-done
}

func TestPickFolderClosesTheDialogWhenTheRequestIsAbandoned(t *testing.T) {
	bp := newBlockingPicker()
	e := pickerEnv(t, bp)
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest("POST", "/settings/pick-folder", strings.NewReader("row=0")).WithContext(ctx)
	req.RemoteAddr, req.Host = localAddr, testAddr
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "http://"+testAddr)
	done := make(chan struct{})
	go func() { e.h.ServeHTTP(httptest.NewRecorder(), req); close(done) }()
	<-bp.entered
	cancel()
	select {
	case <-bp.ctxDone:
	case <-time.After(2 * time.Second):
		t.Fatal("the picker context was not cancelled")
	}
	<-done

	// The slot is free again: the same server accepts a new dialog.
	close(bp.release)
	if rec := e.doFrom(localAddr, "POST", "/settings/pick-folder", url.Values{"row": {"0"}}); rec.Code != http.StatusNoContent {
		t.Errorf("status %d, want 204", rec.Code)
	}
}

func TestPickFolderSlotIsFreedAfterAFinishedDialog(t *testing.T) {
	e := pickerEnv(t, &fakePicker{available: true})
	for i := 0; i < 2; i++ {
		if rec := e.doFrom(localAddr, "POST", "/settings/pick-folder", url.Values{"row": {"0"}}); rec.Code != http.StatusNoContent {
			t.Fatalf("call %d: status %d, want 204", i, rec.Code)
		}
	}
}

func TestPickFolderButtonDisablesItselfWhileTheDialogIsOpen(t *testing.T) {
	e := pickerEnv(t, &fakePicker{available: true})
	body := e.doFrom(localAddr, "GET", "/welcome", nil).Body.String()
	mustContain(t, body, `hx-disabled-elt="this"`, "Elegir carpeta…", "Esperando al selector…")
}
