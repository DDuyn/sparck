package tests

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/dduyn/sparck/internal/library"
)

// postTo sends an empty same-origin form to path.
func (e *askEnv) postTo(path string) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequest("POST", path, nil)
	req.Host = testAddr
	req.Header.Set("Origin", "http://"+testAddr)
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

// remove deletes what path names and checks that it leads back to /ask.
func (e *askEnv) remove(path string) {
	e.t.Helper()
	rec := e.postTo(path)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/ask" {
		e.t.Fatalf("POST %s: status %d, Location %q; want 303 to /ask", path, rec.Code, rec.Header().Get("Location"))
	}
}

func deletePath(number int64) string { return conversationPath(number) + "/delete" }

func TestDeletingAConversationLeavesTheOthers(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))
	gone := e.askIn(0, "instalar Sparck").SavedIn
	kept := e.askIn(0, "instalar otra herramienta").SavedIn

	e.remove(deletePath(gone))

	if status, _ := e.get(conversationPath(gone)); status != http.StatusNotFound {
		t.Errorf("GET the deleted one: status %d, want 404", status)
	}
	_, page := e.get("/ask")
	if paths, _ := listed(page); strings.Join(paths, " ") != conversationPath(kept) {
		t.Errorf("listed %v, want only %s", paths, conversationPath(kept))
	}
	if got := e.saved(kept); len(got) != 1 {
		t.Errorf("the other one has %+v", got)
	}
}

func TestDeletingAConversationThatIsGoneIsNotAnError(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))
	n := e.askIn(0, question).SavedIn

	e.remove(deletePath(n))
	e.remove(deletePath(n))
	e.remove(deletePath(99))
}

// Long enough, and among enough others, to spread over several pages of the file.
func TestNoFileKeepsTheTextOfADeletedConversation(t *testing.T) {
	api := newChatAPI(t, "Así [1].")
	e := newAskEnv(t, ollamaLibrarian(api))
	e.askIn(0, "instalar Sparck antes")
	api.reply = strings.Repeat("Respuesta topacio [1]. ", 400)
	gone := e.askIn(0, "instalar Sparck amatista").SavedIn
	e.askIn(gone, "instalar Sparck berilo")
	api.reply = "Así [1]."
	e.askIn(0, "instalar Sparck después")
	dir := filepath.Dir(e.cfg.Index.Path)

	e.remove(deletePath(gone))

	assertNoFileContains(t, dir, "amatista", "berilo", "topacio")
}

const deleteAll = "/ask/delete"

func TestDeletingAllConversationsLeavesNoneAndNoNumberIsReused(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))
	first := e.askIn(0, "instalar Sparck amatista").SavedIn
	last := e.askIn(0, "instalar Sparck berilo").SavedIn

	e.remove(deleteAll)

	for _, n := range []int64{first, last} {
		if status, _ := e.get(conversationPath(n)); status != http.StatusNotFound {
			t.Errorf("GET %s: status %d, want 404", conversationPath(n), status)
		}
	}
	_, page := e.get("/ask")
	mustNotContain(t, page, `class="conversation-list"`)
	assertNoFileContains(t, filepath.Dir(e.cfg.Index.Path), "amatista", "berilo")
	e.remove(deleteAll) // none left: not an error
	e.reopen(func() {})
	if n := e.askIn(0, question).SavedIn; n <= last {
		t.Errorf("new conversation %d reuses a number up to %d", n, last)
	}
}

func TestANumberDeletedOnItsOwnIsNotReused(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))
	gone := e.askIn(0, question).SavedIn

	e.remove(deletePath(gone))

	if n := e.askIn(0, question).SavedIn; n == gone {
		t.Errorf("number %d reused", n)
	}
}

// deleteControl is the confirmation that unfolds in place: its first click only
// opens it.
func deleteControl(label, action string) *regexp.Regexp {
	return regexp.MustCompile(`<details class="delete[^"]*"[^>]*>\s*<summary>` + label + `</summary>\s*<form [^>]*method="post" action="` + action + `"`)
}

func TestEveryListedConversationAndAllOfThemCanBeDeletedAfterConfirming(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))
	_, page := e.get("/ask")
	mustNotContain(t, page, "Borrar todas", deleteAll)

	a := e.askIn(0, question).SavedIn
	b := e.askIn(0, question).SavedIn

	_, page = e.get("/ask")
	for _, control := range []*regexp.Regexp{
		deleteControl("Borrar", deletePath(a)),
		deleteControl("Borrar", deletePath(b)),
		deleteControl("Borrar todas", deleteAll),
	} {
		if !control.MatchString(page) {
			t.Errorf("the page lacks %s\n%s", control, page)
		}
	}
}

func TestAnOpenSavedConversationCanBeDeleted(t *testing.T) {
	api := newChatAPI(t, "Así [1].")
	e := newAskEnv(t, ollamaLibrarian(api))
	n := e.askIn(0, question).SavedIn

	_, saved := e.get(conversationPath(n))
	if !deleteControl("Borrar", deletePath(n)).MatchString(saved) {
		t.Errorf("the conversation does not offer to delete it\n%s", saved)
	}
	mustContain(t, saved, `<details class="delete conversation-delete" data-conversation="1">`)

	// Nothing saved, nothing to delete: there, hidden, for ask.js.
	api.reply = "NO LO ENCUENTRO"
	_, empty := e.get("/ask")
	for _, page := range []string{empty, e.ask(question, "")} {
		mustContain(t, page, `<details class="delete conversation-delete" data-conversation="" hidden>`)
		mustContain(t, page, `<form class="delete-form" method="post" action="" data-conversation="">`)
	}
}

func TestSavedConversationsAreDeletedWithoutAProvider(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))
	a := e.askIn(0, question).SavedIn
	e.askIn(0, question)
	e.cfg.Librarian = library.LibrarianConfig{}
	e.reopen(func() {})
	_, saved := e.get(conversationPath(a))
	mustContain(t, saved, `action="`+deletePath(a)+`"`)

	e.remove(deletePath(a))
	e.remove(deleteAll)

	_, page := e.get("/ask")
	mustNotContain(t, page, `class="conversation-link"`)
}

func TestDeletingIsProtectedAgainstOtherSitesAndGet(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))
	n := e.askIn(0, question).SavedIn

	for _, path := range []string{deletePath(n), deleteAll} {
		for _, origin := range []string{"", "http://evil.example"} {
			req := httptest.NewRequest("POST", path, nil)
			req.Host = testAddr
			if origin != "" {
				req.Header.Set("Origin", origin)
			}
			rec := httptest.NewRecorder()
			e.h.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Errorf("POST %s from %q: status %d, want 403", path, origin, rec.Code)
			}
		}
		e.get(path)
	}

	if got := e.saved(n); len(got) != 1 {
		t.Errorf("saved turns = %+v, want it untouched", got)
	}
}

func TestAskingInADeletedConversationStartsANewOneWithOnlyTheNewQuestion(t *testing.T) {
	api := newChatAPI(t, "")
	api.replies = []string{"Así [1].", "instalar Sparck", "Así [1]."} // answer, rewrite, answer
	e := newAskEnv(t, ollamaLibrarian(api))
	page := e.ask("instalar Sparck amatista", "") // another tab keeps this page
	form := url.Values{"question": {"instalar Sparck berilo"}, "conversation": {conversationOf(t, page)}, "turn": turns(page)}
	e.remove(deletePath(1))

	e.do("POST", "/ask", form)

	got := e.saved(2)
	if len(got) != 1 || got[0].Question != "instalar Sparck berilo" {
		t.Errorf("saved turns = %+v, want only the new question", got)
	}
}

func TestAConversationDeletedWhileTheAnswerIsWrittenStartsANewOne(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))
	n := e.askIn(0, question).SavedIn
	deleted := false

	a, err := e.lib.Ask(t.Context(), "instalar Sparck berilo", library.Conversation{Number: n}, func(library.Answer) {
		if !deleted { // the first call: the Answer is still to be written
			deleted = true
			e.remove(deletePath(n))
		}
	}, library.Source("docs"))

	if err != nil || !deleted || a.SavedIn == 0 || a.SavedIn == n {
		t.Fatalf("saved in %d, err %v; want a new conversation", a.SavedIn, err)
	}
	if got := e.saved(a.SavedIn); len(got) != 1 || got[0].Question != "instalar Sparck berilo" {
		t.Errorf("saved turns = %+v, want only the new question", got)
	}
}

// Closing the tab must not leave the deletion half done, with the text on disk.
func TestADeletionGoesThroughEvenIfWhoAskedForItLeaves(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))
	one := e.askIn(0, "instalar Sparck amatista").SavedIn
	e.askIn(0, "instalar Sparck berilo")
	gone, cancel := context.WithCancel(t.Context())
	cancel()

	if err := e.lib.DeleteConversation(gone, one); err != nil {
		t.Fatal(err)
	}
	assertNoFileContains(t, filepath.Dir(e.cfg.Index.Path), "amatista")
	if err := e.lib.DeleteConversations(gone); err != nil {
		t.Fatal(err)
	}
	assertNoFileContains(t, filepath.Dir(e.cfg.Index.Path), "berilo")
}

// A process that dies between deleting and cleaning the file leaves the text in
// it: opening it again finishes the job.
func TestOpeningFinishesACleanUpThatWasCutShort(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))
	e.askIn(0, "instalar Sparck amatista")
	dir := filepath.Dir(e.cfg.Index.Path)

	e.reopen(func() {
		db, err := sql.Open("sqlite", filepath.Join(dir, "conversations.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		for _, q := range []string{"DELETE FROM turns", "DELETE FROM conversations"} {
			if _, err := db.Exec(q); err != nil {
				t.Fatal(err)
			}
		}
	})

	assertNoFileContains(t, dir, "amatista")
}

func TestSeveralDeletionsAtOnceAllSucceed(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))
	var numbers []int64
	for range 20 {
		numbers = append(numbers, e.askIn(0, question).SavedIn)
	}

	var wg sync.WaitGroup
	for _, n := range numbers {
		wg.Go(func() {
			if err := e.lib.DeleteConversation(t.Context(), n); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
}
