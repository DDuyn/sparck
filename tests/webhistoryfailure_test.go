package tests

import (
	"database/sql"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	notSaved   = "Esta conversación no se ha podido guardar"
	unreadable = "Las conversaciones no se pueden leer ni guardar"
)

// unopenableHistory reopens e with a directory where the conversations file goes.
func (e *askEnv) unopenableHistory() {
	e.t.Helper()
	path := filepath.Join(filepath.Dir(e.cfg.Index.Path), "conversations.db")
	e.reopen(func() {
		files, err := filepath.Glob(path + "*")
		if err != nil {
			e.t.Fatal(err)
		}
		for _, f := range files {
			if err := os.Remove(f); err != nil {
				e.t.Fatal(err)
			}
		}
		if err := os.Mkdir(path, 0o755); err != nil {
			e.t.Fatal(err)
		}
	})
}

func TestAHistoryThatCannotBeOpenedIsAnnouncedInsteadOfTheList(t *testing.T) {
	logged := captureLog(t)
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))
	e.unopenableHistory()

	for _, path := range []string{"/ask", "/ask/1"} {
		status, page := e.get(path)
		if status != http.StatusOK {
			t.Fatalf("GET %s: status %d, want 200", path, status)
		}
		mustContain(t, page, unreadable, `name="question"`)
		mustNotContain(t, page, "no existe", `class="conversation-list"`, "is a directory")
	}
	mustContain(t, logged(), "is a directory")
	mustContain(t, e.ask(question, ""), "Así", notSaved)
}

func TestASavedConversationThatCannotBeReadIsAnnounced(t *testing.T) {
	logged := captureLog(t)
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))
	n := e.askIn(0, question).SavedIn
	db, err := sql.Open("sqlite", filepath.Join(filepath.Dir(e.cfg.Index.Path), "conversations.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("UPDATE turns SET passages = 'broken'"); err != nil {
		t.Fatal(err)
	}

	status, page := e.get(conversationPath(n))

	if status != http.StatusOK {
		t.Fatalf("status %d, want 200", status)
	}
	mustContain(t, page, unreadable, `name="question"`)
	mustContain(t, logged(), "passages")
}

// breakHistory makes every statement of the given kind on table fail.
func (e *askEnv) breakHistory(kind, table string) {
	e.t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(filepath.Dir(e.cfg.Index.Path), "conversations.db"))
	if err != nil {
		e.t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TRIGGER broken BEFORE " + kind + " ON " + table + " BEGIN SELECT RAISE(FAIL, 'disk detail'); END"); err != nil {
		e.t.Fatal(err)
	}
}

func TestAnAnswerThatCannotBeSavedIsShownWholeWithANotice(t *testing.T) {
	logged := captureLog(t)
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Zafiro turquesa [1].")))
	e.breakHistory("INSERT", "turns")

	rec := e.post(url.Values{"question": {"¿Cómo instalar Sparck?"}})

	if rec.Code != http.StatusOK || rec.Header().Get("Location") != "" {
		t.Fatalf("status %d, Location %q; want the page without redirect", rec.Code, rec.Header().Get("Location"))
	}
	page := rec.Body.String()
	mustContain(t, page, "Zafiro turquesa", "Fragmentos consultados", notSaved)
	mustNotContain(t, page, "disk detail")
	mustContain(t, logged(), "disk detail")
	mustNotContain(t, logged(), "Zafiro", "instalar Sparck")

	// Without JavaScript the page is painted again with the next question.
	next := e.do("POST", "/ask", url.Values{"question": {" "}, "turn": turns(page)})
	mustContain(t, next, notSaved)
}

func TestTheStreamSaysThatTheAnswerCouldNotBeSaved(t *testing.T) {
	e, api := gatedEnv(t, "ollama")
	e.breakHistory("INSERT", "turns")
	s := e.stream(question)
	api.write(t, "Descarga el binario [1].")
	if u := s.next(); strings.Contains(u.Result, notSaved) {
		t.Errorf("notice while the Answer is being written: %s", u.Result)
	}
	close(api.parts)

	last, _ := s.rest()

	mustContain(t, last.Result, "Descarga el binario", notSaved)
}

func TestNothingToSaveCarriesNoNotice(t *testing.T) {
	for name, reply := range map[string]string{"not found": "NO LO ENCUENTRO", "foreign": "PREGUNTA AJENA"} {
		t.Run(name, func(t *testing.T) {
			e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, reply)))
			e.breakHistory("INSERT", "turns")

			mustNotContain(t, e.ask(question, ""), notSaved)
		})
	}
}
