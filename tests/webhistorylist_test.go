package tests

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/dduyn/sparck/internal/library"
	"github.com/dduyn/sparck/internal/web"
)

var conversationLink = regexp.MustCompile(`<a class="conversation-link" href="(/ask/\d+)">([^<]*)</a>`)

// listed returns the addresses and names of the conversations the page lists, in order.
func listed(page string) (paths, names []string) {
	for _, m := range conversationLink.FindAllStringSubmatch(page, -1) {
		paths, names = append(paths, m[1]), append(names, m[2])
	}
	return paths, names
}

func conversationPath(number int64) string { return "/ask/" + strconv.FormatInt(number, 10) }

func TestTheAskPageListsSavedConversationsNewestFirst(t *testing.T) {
	api := newChatAPI(t, "Así [1].")
	e := newAskEnv(t, ollamaLibrarian(api))
	older := e.askIn(0, "instalar Sparck").SavedIn
	newer := e.askIn(0, "instalar otra herramienta").SavedIn

	_, page := e.get("/ask")

	paths, names := listed(page)
	if want := []string{conversationPath(newer), conversationPath(older)}; strings.Join(paths, " ") != strings.Join(want, " ") {
		t.Fatalf("listed %v, want %v", paths, want)
	}
	if names[0] != "instalar otra herramienta" || names[1] != "instalar Sparck" {
		t.Errorf("names = %q", names)
	}
	asked := e.saved(newer)[0].Asked
	mustContain(t, page, `>`+asked.Format("2006-01-02 15:04")+`</time>`)
}

func TestContinuingAConversationMovesItUpAndKeepsItsFirstName(t *testing.T) {
	api := newChatAPI(t, "Así [1].")
	e := newAskEnv(t, ollamaLibrarian(api))
	older := e.askIn(0, "instalar Sparck").SavedIn
	newer := e.askIn(0, "instalar otra herramienta").SavedIn

	e.askIn(older, "instalar de nuevo")

	_, page := e.get("/ask")
	paths, names := listed(page)
	if len(paths) != 2 || paths[0] != conversationPath(older) || paths[1] != conversationPath(newer) {
		t.Fatalf("listed %v, want the continued one first, once", paths)
	}
	if names[0] != "instalar Sparck" {
		t.Errorf("name = %q, want the first question", names[0])
	}
}

func TestALongNameIsTrimmedInTheList(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))
	long := "instalar " + strings.Repeat("ñ", 200) + " Sparck"
	e.askIn(0, long)

	_, page := e.get("/ask")

	_, names := listed(page)
	if want := "instalar " + strings.Repeat("ñ", 111) + "…"; len(names) != 1 || names[0] != want {
		t.Errorf("names = %q, want %q", names, want)
	}
}

const onlyHere = "Las conversaciones se guardan solo en este equipo."

func TestWithoutConversationsThereIsNoListOnlyWhereTheyAreKept(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))

	_, page := e.get("/ask")

	mustContain(t, page, onlyHere)
	mustNotContain(t, page, `class="conversation-list"`, "Ver todas")
}

// unlistable is a library whose conversations cannot be read.
type unlistable struct{ *library.Library }

func (unlistable) Conversations(context.Context) ([]library.ConversationSummary, error) {
	return nil, errors.New("disk detail")
}

func TestAHistoryThatCannotBeListedDoesNotStopThePage(t *testing.T) {
	logged := captureLog(t)
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))
	h, err := web.New(unlistable{e.lib}, testAddr)
	if err != nil {
		t.Fatal(err)
	}
	e.h = h

	status, page := e.get("/ask")

	if status != http.StatusOK {
		t.Fatalf("status %d, want 200", status)
	}
	mustContain(t, page, `name="question"`)
	mustNotContain(t, page, `id="conversations"`, onlyHere, "disk detail")
	mustContain(t, logged(), "disk detail")
}

func TestOnlyThe30NewestAreListedUntilAllAreAskedFor(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))
	var first int64
	for i := range 30 {
		n := e.askIn(0, "instalar Sparck").SavedIn
		if i == 0 {
			first = n
		}
	}
	_, page := e.get("/ask")
	if paths, _ := listed(page); len(paths) != 30 {
		t.Fatalf("listed %d, want 30", len(paths))
	}
	mustNotContain(t, page, "Ver todas")

	newest := e.askIn(0, "instalar Sparck").SavedIn

	_, page = e.get("/ask")
	paths, _ := listed(page)
	if len(paths) != 30 || paths[0] != conversationPath(newest) || slices.Contains(paths, conversationPath(first)) {
		t.Fatalf("listed %v, want the 30 newest", paths)
	}
	mustContain(t, page, `href="/ask?all=1#conversations">Ver todas</a>`)

	_, page = e.get("/ask?all=1")
	if paths, _ := listed(page); len(paths) != 31 || paths[30] != conversationPath(first) {
		t.Errorf("listed %v, want all 31", paths)
	}
	mustNotContain(t, page, "Ver todas")
}

const (
	hiddenNav = `<nav class="ask-nav" aria-label="Conversación" hidden>`
	shownNav  = `<nav class="ask-nav" aria-label="Conversación">`
	navLinks  = `<a href="/ask">Nueva conversación</a> <a href="/ask?view=list#conversations">Conversaciones</a>`
)

func TestAnOpenConversationOffersTheWayOutInsteadOfTheList(t *testing.T) {
	api := newChatAPI(t, "Así [1].")
	e := newAskEnv(t, ollamaLibrarian(api))
	n := e.askIn(0, question).SavedIn

	_, empty := e.get("/ask")
	mustContain(t, empty, hiddenNav+navLinks)
	mustNotContain(t, empty, `class="ask-new"`)

	_, saved := e.get(conversationPath(n))
	api.reply = "NO LO ENCUENTRO"
	unsaved := e.ask(question, "") // open, though nothing of it is kept
	for _, page := range []string{saved, unsaved} {
		mustContain(t, page, shownNav+navLinks)
		mustNotContain(t, page, `id="conversations"`, `class="ask-new"`)
	}

	// The panel keeps its own link beside the button.
	_, panel := e.get("/ask/panel")
	mustContain(t, panel, `class="ask-new" href="/ask" hidden`)
	mustNotContain(t, panel, `id="conversations"`, `class="ask-nav"`)
}

func TestWithoutProviderConversationsAreStillListedAndRead(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Descarga el binario [1].")))
	n := e.askIn(0, question).SavedIn
	e.cfg.Librarian = library.LibrarianConfig{}
	e.reopen(func() {})

	_, list := e.get("/ask")
	paths, _ := listed(list)
	if len(paths) != 1 || paths[0] != conversationPath(n) {
		t.Errorf("listed %v", paths)
	}
	status, page := e.get(conversationPath(n))
	if status != http.StatusOK {
		t.Fatalf("status %d", status)
	}
	mustContain(t, page, question, "Descarga el binario", `class="citation"`, "Fragmentos consultados", shownNav)
	for _, body := range []string{list, page} {
		mustContain(t, body, `href="/settings/librarian"`)
		mustNotContain(t, body, `name="question"`)
	}
}

func TestAQuestionWithHTMLIsShownAsText(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))
	n := e.askIn(0, `instalar <img src=x onerror="alert(1)">`).SavedIn

	for _, path := range []string{"/ask", conversationPath(n)} {
		_, page := e.get(path)
		mustContain(t, page, "instalar &lt;img src=x onerror=")
		mustNotContain(t, page, "<img src=x")
	}
}

// A link that differs from the current address only in its fragment does not
// load anything: after an unsaved Answer, without JavaScript, that address is /ask.
func TestTheWayToTheListLoadsThePageEvenFromAsk(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "NO LO ENCUENTRO")))

	page := e.ask(question, "")

	m := regexp.MustCompile(`<a href="([^"]*)">Conversaciones</a>`).FindStringSubmatch(page)
	if m == nil {
		t.Fatalf("the page does not lead to the list\n%s", page)
	}
	if address, _, _ := strings.Cut(m[1], "#"); address == "/ask" {
		t.Errorf("link %q only moves within /ask", m[1])
	}
}
