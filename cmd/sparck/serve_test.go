package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// recorder is a fake browser opener.
type recorder struct {
	mu   sync.Mutex
	urls []string
	err  error
	ch   chan string
}

func newRecorder() *recorder { return &recorder{ch: make(chan string, 4)} }

func (r *recorder) open(url string) error {
	r.mu.Lock()
	r.urls = append(r.urls, url)
	r.mu.Unlock()
	r.ch <- url
	return r.err
}

func (r *recorder) opened() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.urls...)
}

// serveEnv returns an env with a config serving on a free port, and that address.
func serveEnv(t *testing.T) (*env, *recorder, string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	return serveEnvAt(t, addr)
}

func serveEnvAt(t *testing.T, addr string) (*env, *recorder, string) {
	t.Helper()
	e, _, _ := testEnv(t)
	cfg := filepath.Join(e.WorkDir, "sparck.yaml")
	yaml := fmt.Sprintf("server:\n  addr: %s\nindex:\n  path: %s\n", addr, filepath.Join(e.WorkDir, "i.db"))
	if err := os.WriteFile(cfg, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	rec := newRecorder()
	e.Open = rec.open
	return e, rec, addr
}

// runServe runs `sparck serve args...` in the background and returns a stop
// function that cancels it and returns the exit code.
func runServe(t *testing.T, e *env, args ...string) (stop func() int) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	e.Ctx = ctx
	done := make(chan int, 1)
	go func() { done <- e.run(append([]string{"serve"}, args...)) }()
	return func() int {
		cancel()
		select {
		case code := <-done:
			return code
		case <-time.After(10 * time.Second):
			t.Fatal("serve did not stop")
			return -1
		}
	}
}

func waitURL(t *testing.T, rec *recorder) string {
	t.Helper()
	select {
	case u := <-rec.ch:
		return u
	case <-time.After(10 * time.Second):
		t.Fatal("the browser was never opened")
		return ""
	}
}

func TestServeOpensTheBrowserOnceListening(t *testing.T) {
	e, rec, addr := serveEnv(t)
	stop := runServe(t, e)

	url := waitURL(t, rec)

	if want := "http://" + addr; url != want && url != want+"/" {
		t.Errorf("opened %q, want http://%s", url, addr)
	}
	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("the server should already be listening: %v", err)
	}
	resp.Body.Close()
	if code := stop(); code != 0 {
		t.Errorf("exit code = %d", code)
	}
}

func TestServeNoOpenDoesNotOpenTheBrowser(t *testing.T) {
	e, rec, addr := serveEnv(t)
	stop := runServe(t, e, "-no-open")
	waitListening(t, addr)

	stop()

	if got := rec.opened(); len(got) != 0 {
		t.Errorf("opened %v, want nothing", got)
	}
}

func waitListening(t *testing.T, addr string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if c, err := net.Dial("tcp", addr); err == nil {
			c.Close()
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the server never started listening")
}

func TestServeKeepsRunningWhenTheBrowserFailsToOpen(t *testing.T) {
	e, rec, _ := serveEnv(t)
	rec.err = fmt.Errorf("no browser")
	stop := runServe(t, e)
	waitURL(t, rec)

	code := stop()

	if code != 0 {
		t.Errorf("exit code = %d, want 0 (a browser failure is only a warning)", code)
	}
}

func TestServeOnAnAddressUsedByAnotherSparckOpensItAndExits(t *testing.T) {
	first, firstRec, addr := serveEnv(t)
	stopFirst := runServe(t, first)
	waitURL(t, firstRec)
	defer stopFirst()

	second, secondRec, _ := serveEnvAt(t, addr)
	var out strings.Builder
	second.Stdout = &out

	code := second.run([]string{"serve"})

	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	got := secondRec.opened()
	if len(got) != 1 || !strings.Contains(got[0], addr) {
		t.Errorf("opened %v, want the running instance at %s", got, addr)
	}
	if !strings.Contains(out.String(), "Sparck ya está en marcha en") {
		t.Errorf("stdout = %q", out.String())
	}
}

func TestServeOnAnAddressUsedByAnotherProgramFails(t *testing.T) {
	other := httptest.NewServer(http.NotFoundHandler())
	defer other.Close()
	e, rec, _ := serveEnvAt(t, strings.TrimPrefix(other.URL, "http://"))
	var stderr strings.Builder
	e.Stderr = &stderr

	code := e.run([]string{"serve"})

	if code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "server.addr") {
		t.Errorf("stderr = %q, should suggest changing server.addr", stderr.String())
	}
	if got := rec.opened(); len(got) != 0 {
		t.Errorf("opened %v, want nothing", got)
	}
}

func TestServeSavesSettingsIntoTheResolvedConfigFile(t *testing.T) {
	e, rec, addr := serveEnv(t)
	stop := runServe(t, e)
	waitURL(t, rec)
	docs := t.TempDir()
	if err := os.WriteFile(filepath.Join(docs, "a.md"), []byte("# A\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	form := url.Values{"path": {docs}, "name": {"docs"}}
	req, _ := http.NewRequest("POST", "http://"+addr+"/welcome", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "http://"+addr)
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Errorf("status = %d, want 303", resp.StatusCode)
	}
	data, err := os.ReadFile(filepath.Join(e.WorkDir, "sparck.yaml"))
	if err != nil || !strings.Contains(string(data), docs) {
		t.Errorf("the source should be saved in the resolved sparck.yaml; err=%v\n%s", err, data)
	}
	stop()
}

// fakePicker is a folder picker that always chooses folder.
type fakePicker struct{ folder string }

func (f fakePicker) Available() bool { return true }
func (f fakePicker) Pick(context.Context, string) (string, bool, error) {
	return f.folder, true, nil
}

func TestServeConnectsTheFolderPickerToTheWeb(t *testing.T) {
	e, rec, addr := serveEnv(t)
	docs := t.TempDir()
	e.Picker = fakePicker{folder: docs}
	stop := runServe(t, e)
	waitURL(t, rec)

	resp, err := http.Get("http://" + addr + "/welcome")
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(page), `hx-post="/settings/pick-folder"`) {
		t.Error("the welcome page should offer the folder picker")
	}

	form := url.Values{"row": {"0"}}
	req, _ := http.NewRequest("POST", "http://"+addr+"/settings/pick-folder", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "http://"+addr)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), docs) {
		t.Errorf("status %d, body %q; want 200 with the picked folder %s", resp.StatusCode, body, docs)
	}
	stop()
}
