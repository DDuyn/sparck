package tests

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dduyn/sparck/internal/library"
	"github.com/dduyn/sparck/internal/web"
)

// askIn asks through the façade, in the saved conversation number (0: none yet).
func (e *askEnv) askIn(number int64, question string) library.Answer {
	e.t.Helper()
	a, err := e.lib.Ask(e.t.Context(), question, library.Conversation{Number: number}, nil, library.Source("docs"))
	if err != nil {
		e.t.Fatal(err)
	}
	return a
}

// saved returns what is kept of the conversation number.
func (e *askEnv) saved(number int64) []library.SavedTurn {
	e.t.Helper()
	turns, err := e.lib.SavedTurns(e.t.Context(), number)
	if err != nil {
		e.t.Fatal(err)
	}
	return turns
}

// historyBytes is everything on disk of the conversations file.
func (e *askEnv) historyBytes() []byte {
	e.t.Helper()
	files, err := filepath.Glob(filepath.Join(filepath.Dir(e.cfg.Index.Path), "conversations.db*"))
	if err != nil {
		e.t.Fatal(err)
	}
	var all []byte
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			e.t.Fatal(err)
		}
		all = append(all, data...)
	}
	return all
}

func TestAFinishedAnswerIsSavedWithTheQuestionAsTypedAndItsFragments(t *testing.T) {
	api := newChatAPI(t, "")
	api.replies = []string{"Descarga el binario [1].", "¿Cómo instalar Sparck?", "Ejecútalo [1]."}
	e := newAskEnv(t, ollamaLibrarian(api))
	before := time.Now().Truncate(time.Second)

	first := e.askIn(0, question)
	a, err := e.lib.Ask(t.Context(), followUpQuestion, library.Conversation{
		Number: first.SavedIn, Turns: []library.Turn{{Question: question, Reply: first.Reply}},
	}, nil, library.Source("docs"))
	if err != nil {
		t.Fatal(err)
	}

	if first.SavedIn == 0 || a.SavedIn != first.SavedIn {
		t.Fatalf("saved in %d and %d, want the same conversation", first.SavedIn, a.SavedIn)
	}
	got := e.saved(a.SavedIn)
	if len(got) != 2 {
		t.Fatalf("saved turns = %+v, want 2", got)
	}
	if got[0].Question != question || got[1].Question != followUpQuestion || got[1].Reply != "Ejecútalo [1]." {
		t.Errorf("saved %+v, want the questions as typed and the replies", got)
	}
	if got[0].Asked.Before(before) || got[0].Asked.After(time.Now()) {
		t.Errorf("Asked = %v", got[0].Asked)
	}
	p := got[0].Passages[0]
	if p.Source != "docs" || p.Path != "guia.md" || p.Anchor == "" || p.Title != "Guía" || p.Breadcrumb == "" || p.Content != "" {
		t.Errorf("saved Fragment = %+v, want its name and link without its text", p)
	}
	if bytes.Contains(e.historyBytes(), []byte("para instalar Sparck.")) {
		t.Error("the conversations file holds the text of a Fragment")
	}
}

func TestOnlyAFinishedAnswerCreatesAConversation(t *testing.T) {
	cases := map[string]func(*chatAPI){
		"not found":       func(c *chatAPI) { c.reply = "NO LO ENCUENTRO" },
		"foreign":         func(c *chatAPI) { c.reply = "PREGUNTA AJENA" },
		"no citations":    func(c *chatAPI) { c.reply = "Zafiro turquesa." },
		"failed":          func(c *chatAPI) { c.status = 500 },
		"failed half way": func(c *chatAPI) { c.body = `{"message":{"content":"Medias [1]."}}` + "\n" },
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			api := newChatAPI(t, "")
			setup(api)
			e := newAskEnv(t, ollamaLibrarian(api))

			if a := e.askIn(0, question); a.SavedIn != 0 {
				t.Errorf("saved in %d, want nothing saved", a.SavedIn)
			}
			if _, err := e.lib.SavedTurns(t.Context(), 1); err == nil {
				t.Error("there is a conversation, want none")
			}
		})
	}
}

func TestAStoppedQuestionIsNotSaved(t *testing.T) {
	e, api := gatedEnv(t, "ollama")
	s := e.stream(question)
	api.write(t, "Descarga el binario [1].")
	s.cancel()
	<-api.cancelled

	if _, err := e.lib.SavedTurns(t.Context(), 1); err == nil {
		t.Error("the stopped question was saved")
	}
}

func TestTheConversationsFileSitsBesideTheIndexForItsOwnerOnly(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))
	e.askIn(0, question)

	info, err := os.Stat(filepath.Join(filepath.Dir(e.cfg.Index.Path), "conversations.db"))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("permissions = %v, want 0600", info.Mode().Perm())
	}
}

func TestAConversationThatIsGoneStartsANewOneWithOnlyTheNewQuestion(t *testing.T) {
	api := newChatAPI(t, "Así [1].")
	e := newAskEnv(t, ollamaLibrarian(api))

	a := e.askIn(77, question)

	if a.SavedIn == 0 || a.SavedIn == 77 {
		t.Fatalf("saved in %d, want a new conversation", a.SavedIn)
	}
	if got := e.saved(a.SavedIn); len(got) != 1 {
		t.Errorf("saved turns = %+v, want only the new one", got)
	}
}

func TestAHistoryThatCannotBeOpenedDoesNotStopAsking(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "conversations.db"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := e.cfg
	cfg.Index.Path = filepath.Join(dir, "i.db")
	lib, err := library.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lib.Close() })
	mustIndex(t, lib)

	a, err := lib.Ask(t.Context(), question, library.Conversation{}, nil)

	if err != nil || a.HTML == "" || a.SavedIn != 0 || !strings.Contains(a.HTML, "Así") {
		t.Errorf("Answer %+v, err %v; want an unsaved Answer", a, err)
	}
}

// get requests path and returns the status and the page.
func (e *askEnv) get(path string) (int, string) {
	e.t.Helper()
	req := httptest.NewRequest("GET", path, nil)
	req.Host = testAddr
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

// reopen closes the library and opens it again, with its web.
func (e *askEnv) reopen(between func()) {
	e.t.Helper()
	if err := e.lib.Close(); err != nil {
		e.t.Fatal(err)
	}
	between()
	lib, err := library.Open(e.cfg)
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { lib.Close() })
	mustIndex(e.t, lib)
	h, err := web.New(lib, testAddr)
	if err != nil {
		e.t.Fatal(err)
	}
	e.lib, e.h = lib, h
}

func TestASavedConversationHasItsOwnAddress(t *testing.T) {
	api := newChatAPI(t, "")
	api.replies = []string{"Descarga el binario [1].", "instalar Sparck", "Ejecútalo después [1]."}
	e := newAskEnv(t, ollamaLibrarian(api))
	n := e.askIn(0, question).SavedIn
	if _, err := e.lib.Ask(t.Context(), followUpQuestion, library.Conversation{Number: n, Turns: []library.Turn{{Question: question}}}, nil, library.Source("docs")); err != nil {
		t.Fatal(err)
	}
	path := "/ask/" + strconv.FormatInt(n, 10)

	check := func() {
		t.Helper()
		status, page := e.get(path)
		if status != http.StatusOK {
			t.Fatalf("GET %s: status %d", path, status)
		}
		mustContain(t, page, question, "Descarga el binario", followUpQuestion, "Ejecútalo después",
			`<a class="citation" href="/doc/docs/guia.md#instalaci%C3%B3n-de-sparck">[1]</a>`, "Fragmentos consultados")
		if strings.Index(page, "Descarga el binario") > strings.Index(page, "Ejecútalo después") {
			t.Error("the Answers are not in the order they were asked")
		}
		if got := len(turns(page)); got != 2 {
			t.Errorf("the page carries %d turns, want 2", got)
		}
	}
	check()
	e.reopen(func() {})
	check()
	e.reopen(func() {
		files, _ := filepath.Glob(e.cfg.Index.Path + "*")
		for _, f := range files {
			if err := os.Remove(f); err != nil {
				t.Fatal(err)
			}
		}
	})
	check()
}

func TestAnUnknownConversationIsNotFound(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))
	for _, path := range []string{"/ask/99", "/ask/abc", "/ask/0", "/ask/-1", "/ask/99999999999999999999"} {
		status, page := e.get(path)
		if status != http.StatusNotFound {
			t.Errorf("GET %s: status %d, want 404", path, status)
		}
		mustContain(t, page, "Esta conversación no existe")
	}
}

// post sends the ask form and returns the response as it is, redirects included.
func (e *askEnv) post(form url.Values) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequest("POST", "/ask", strings.NewReader(form.Encode()))
	req.Host = testAddr
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "http://"+testAddr)
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

var conversationField = regexp.MustCompile(`name="conversation" value="([^"]*)"`)

func conversationOf(t *testing.T, page string) string {
	t.Helper()
	m := conversationField.FindStringSubmatch(page)
	if m == nil {
		t.Fatalf("the form carries no conversation\n%s", page)
	}
	return m[1]
}

func TestWithoutJavaScriptASavedAnswerRedirectsToItsConversation(t *testing.T) {
	api := newChatAPI(t, "Así [1].")
	e := newAskEnv(t, ollamaLibrarian(api))

	rec := e.post(url.Values{"question": {question}, "source": {"other"}})

	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/ask/1?source=other" {
		t.Fatalf("status %d, Location %q; want 303 to /ask/1?source=other", rec.Code, rec.Header().Get("Location"))
	}
	_, page := e.get(rec.Header().Get("Location"))
	mustContain(t, page, `<option value="other" selected`, question)
	if got := conversationOf(t, page); got != "1" {
		t.Errorf("the form carries conversation %q, want 1", got)
	}
	if rec := e.post(url.Values{"question": {question}}); rec.Header().Get("Location") != "/ask/2" {
		t.Errorf("Location = %q, want /ask/2 without a Source", rec.Header().Get("Location"))
	}
}

func TestAQuestionInASavedConversationIsAddedToItAndUnderstoodWithIt(t *testing.T) {
	api := newChatAPI(t, "")
	api.replies = []string{"Descarga el binario [1].", "instalar Sparck", "Ejecútalo [1]."}
	e := newAskEnv(t, ollamaLibrarian(api))
	page := e.ask(question, "docs")

	page = e.do("POST", "/ask", url.Values{"question": {followUpQuestion}, "source": {"docs"},
		"conversation": {conversationOf(t, page)}, "turn": turns(page)})

	mustContain(t, api.message(t, 1), question, "Descarga el binario", followUpQuestion)
	if got := e.saved(1); len(got) != 2 {
		t.Errorf("saved turns = %+v, want 2", got)
	}
	if got := conversationOf(t, page); got != "1" {
		t.Errorf("the form carries conversation %q, want 1", got)
	}
}

func TestWhatWasNotSavedStillCountsForTheFollowUp(t *testing.T) {
	api := newChatAPI(t, "")
	api.replies = []string{"Descarga el binario [1].", "instalar Sparck", "NO LO ENCUENTRO", "instalar Sparck", "Así [1]."}
	e := newAskEnv(t, ollamaLibrarian(api))
	page := e.ask(question, "docs")

	// Nothing saved: no redirect, the page as before, still in the conversation.
	rec := e.post(url.Values{"question": {"¿Y el zafiro?"}, "conversation": {"1"}, "turn": turns(page)})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200 for an unsaved answer", rec.Code)
	}
	page = rec.Body.String()
	mustContain(t, page, "No lo encuentro", "Descarga el binario")
	if got := conversationOf(t, page); got != "1" {
		t.Errorf("the form carries conversation %q, want 1", got)
	}
	e.post(url.Values{"question": {followUpQuestion}, "conversation": {"1"}, "turn": turns(page)})

	mustContain(t, api.message(t, 3), "¿Y el zafiro?")
	if got := e.saved(1); len(got) != 2 {
		t.Errorf("saved turns = %+v, want the two answered ones", got)
	}
}

func TestTheStreamCarriesTheConversationOnlyInItsLastLine(t *testing.T) {
	e, api := gatedEnv(t, "ollama")
	s := e.stream(question)
	if n := s.next().Conversation; n != 0 {
		t.Errorf("conversation %d before the Answer", n)
	}
	api.write(t, "Descarga el binario [1].")
	if n := s.next().Conversation; n != 0 {
		t.Errorf("conversation %d before the last line", n)
	}
	close(api.parts)

	last, _ := s.rest()

	if last.Conversation != 1 {
		t.Errorf("last line carries conversation %d, want 1", last.Conversation)
	}
}

// The page takes the address the last line gives: a conversation that is gone
// must not travel back in it.
func TestAnUnsavedAnswerCarriesNoConversationInTheStream(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "NO LO ENCUENTRO")))
	req := httptest.NewRequest("POST", "/ask", strings.NewReader(url.Values{"question": {question}, "conversation": {"77"}}.Encode()))
	req.Host = testAddr
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "http://"+testAddr)
	req.Header.Set("Accept", "application/x-ndjson")
	rec := httptest.NewRecorder()

	e.h.ServeHTTP(rec, req)

	mustContain(t, rec.Body.String(), `"done":true`)
	mustNotContain(t, rec.Body.String(), `"conversation":`)
}
