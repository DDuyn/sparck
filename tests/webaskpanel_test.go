package tests

import (
	"strings"
	"testing"

	"github.com/dduyn/sparck/internal/library"
)

func TestTheLibrarianFloatsOnEveryPage(t *testing.T) {
	get := kitServer(t)

	for _, path := range []string{"/", "/doc/kit/constitution.md", "/specs", "/settings"} {
		body := get("GET", path).Body.String()

		// Without JavaScript it is a plain link to the full page.
		mustContain(t, body, `id="librarian-button" class="librarian-button" href="/ask"`, `aria-label="Preguntar al Bibliotecario"`,
			`data-character="raven"`, `id="ask-panel"`, `<script src="/static/askpanel.js" defer></script>`)
	}
}

// Going back restores only what is inside the history element: a conversation
// in the panel must survive it.
func TestThePanelIsOutsideWhatHistoryRestores(t *testing.T) {
	body := kitServer(t)("GET", "/").Body.String()

	_, after, ok := strings.Cut(body, `<div class="layout" hx-history-elt>`)
	inside, _, found := strings.Cut(after, `id="librarian-button"`)
	if !ok || !found {
		t.Fatal("the page has no history element followed by the floating button")
	}
	if open, closed := strings.Count(inside, "<div"), strings.Count(inside, "</div>"); closed != open+1 {
		t.Errorf("%d <div> opened and %d closed before the panel: it is inside the history element", open, closed)
	}
}

func TestPanelIsTheAskFormWithoutThePageAroundIt(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))

	body := e.do("GET", "/ask/panel", nil)

	mustContain(t, body, `id="panel-ask-form"`, `for="panel-question"`, `id="panel-question"`, `action="/ask"`,
		`class="ask-output"`, `class="ask-stop" hidden`, `granite-test`, `<option value="other">`)
	// Both forms can be in the document at once, so they cannot share ids.
	mustNotContain(t, body, "<html", `id="page"`, `id="ask-form"`, `id="question"`)
}

func TestPanelWithoutProviderLeadsToSettings(t *testing.T) {
	e := newAskEnv(t, library.LibrarianConfig{})

	mustContain(t, e.do("GET", "/ask/panel", nil), "Aún no tiene Proveedor", `href="/settings/librarian"`)
}

func TestAnEmptyQuestionShowsTheConversationOnThePage(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Descarga el binario [1].")))
	turn := turns(e.ask(question, ""))

	body := e.do("POST", "/ask", map[string][]string{"question": {""}, "turn": turn})

	mustContain(t, result(t, body), "Descarga el binario")
	mustContain(t, body, "puede encontrar menos")
}
