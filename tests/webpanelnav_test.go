package tests

import (
	"strings"
	"testing"
)

// panelHead returns the header of the floating panel of a page.
func panelHead(t *testing.T, page string) string {
	t.Helper()
	_, after, ok := strings.Cut(page, `<header class="ask-panel-head">`)
	head, _, found := strings.Cut(after, "</header>")
	if !ok || !found {
		t.Fatalf("the page has no panel header\n%s", page)
	}
	return head
}

func TestThePanelHeaderOffersANewConversationAndTheList(t *testing.T) {
	head := panelHead(t, kitServer(t)("GET", "/").Body.String())

	// The list is a page of the application: going there keeps the panel.
	mustContain(t, head,
		`<a class="ask-new" href="/ask" hx-boost="false" aria-label="Nueva conversación" title="Nueva conversación">`,
		`<a class="ask-history" href="/ask?view=list#conversations" aria-label="Conversaciones" title="Conversaciones">`)
}

func TestANewConversationIsNotOfferedBesideTheAskButton(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))

	mustNotContain(t, e.do("GET", "/ask/panel", nil), "Nueva conversación")
}

func TestThePanelStartsEmptyWithSavedConversations(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Descarga el binario [1].")))
	e.askIn(0, question)

	body := e.do("GET", "/ask/panel", nil)

	mustContain(t, body, `name="conversation" value=""`, `<div class="ask-output"></div>`)
	mustNotContain(t, body, question, "Descarga el binario", `name="turn"`)
}
