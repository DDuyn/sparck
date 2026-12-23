package tests

import (
	"bytes"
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

func TestADamagedConversationsFileIsLeftAsItIs(t *testing.T) {
	cases := map[string]func(data []byte) []byte{
		"not a database": func([]byte) []byte { return []byte(strings.Repeat("garbage ", 1024)) },
		// The header and the schema stay readable: only opening it goes well.
		"broken pages": func(data []byte) []byte {
			const page = 4096
			for i := len(data) - page; i < len(data); i++ {
				data[i] = 0xA5
			}
			return data
		},
	}
	for name, damage := range cases {
		t.Run(name, func(t *testing.T) {
			logged := captureLog(t)
			e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))
			for range 40 {
				e.askIn(0, "instalar Sparck "+strings.Repeat("zafiro ", 100))
			}
			path := filepath.Join(filepath.Dir(e.cfg.Index.Path), "conversations.db")
			var damaged []byte
			e.reopen(func() {
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				damaged = damage(data)
				if err := os.WriteFile(path, damaged, 0o600); err != nil {
					t.Fatal(err)
				}
			})

			_, page := e.get("/ask")
			mustContain(t, page, unreadable)
			mustContain(t, e.ask(question, ""), "Así", notSaved)
			if got := searchPaths(t, e.lib, "zafiro"); len(got) == 0 {
				t.Error("search finds nothing")
			}
			e.postTo("/ask/delete")
			if err := e.lib.Close(); err != nil {
				t.Fatal(err)
			}

			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(after, damaged) {
				t.Error("the damaged file was rewritten")
			}
			mustContain(t, logged(), "conversations will not be saved")
			mustNotContain(t, logged(), "zafiro")
		})
	}
}

const notDeleted = "No se ha podido completar el borrado"

func TestAFailedDeletionIsAnnouncedAndNotReportedAsDone(t *testing.T) {
	logged := captureLog(t)
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Zafiro turquesa [1].")))
	n := e.askIn(0, question).SavedIn
	e.breakHistory("DELETE", "turns")

	for _, path := range []string{deletePath(n), "/ask/delete"} {
		rec := e.postTo(path)

		if rec.Code != http.StatusInternalServerError || rec.Header().Get("Location") != "" {
			t.Errorf("POST %s: status %d, Location %q; want 500", path, rec.Code, rec.Header().Get("Location"))
		}
		// htmx would otherwise leave the browser on an address that only takes POST.
		if got := rec.Header().Get("HX-Push-Url"); got != "false" {
			t.Errorf("POST %s: HX-Push-Url = %q, want false", path, got)
		}
		mustContain(t, rec.Body.String(), notDeleted)
		mustNotContain(t, rec.Body.String(), "disk detail")
	}
	if got := e.saved(n); len(got) != 1 {
		t.Errorf("saved turns = %+v, want it still there", got)
	}
	mustContain(t, logged(), "disk detail")
	mustNotContain(t, logged(), "Zafiro", "instalar Sparck")
}

func TestDeletingWithAHistoryThatCannotBeOpenedSaysItWasNotDone(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))
	e.unopenableHistory()

	rec := e.postTo("/ask/delete")

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status %d, want 500", rec.Code)
	}
	mustContain(t, rec.Body.String(), notDeleted)
}

// After a crash the last Answers are still in the -wal: opening a damaged file
// must not pour them into it.
func TestADamagedConversationsFileKeepsItsPendingWal(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))
	for range 40 {
		e.askIn(0, "instalar Sparck "+strings.Repeat("zafiro ", 100))
	}
	path := filepath.Join(filepath.Dir(e.cfg.Index.Path), "conversations.db")
	read := func(p string) []byte {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	write := func(p string, data []byte) {
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// Reopening empties the -wal: only the last Answer is left in it.
	e.reopen(func() {})
	e.askIn(0, question)
	data, wal := read(path), read(path+"-wal")
	e.reopen(func() {
		const page = 4096
		for i := 3 * page; i < 4*page; i++ {
			data[i] = 0xA5
		}
		write(path, data)
		write(path+"-wal", wal)
	})

	_, listPage := e.get("/ask")
	mustContain(t, listPage, unreadable)
	if err := e.lib.Close(); err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(read(path), data) {
		t.Error("the damaged file was rewritten")
	}
	if !bytes.Equal(read(path+"-wal"), wal) {
		t.Error("the -wal was rewritten")
	}
}
