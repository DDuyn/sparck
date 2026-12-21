package tests

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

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
	mustContain(t, rec.Body.String(), `id="preview-1"`, ">Ya hay un selector abierto<")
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
