package tests

import "testing"

// The styles of the reader (code, tables, quotes) hang from this class.
func TestTheAnswerIsStyledLikeADocument(t *testing.T) {
	const reply = "Usa `sparck serve` [1].\n\n| a | b |\n|---|---|\n| 1 | 2 |"
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, reply)))

	mustContain(t, result(t, e.ask(question, "docs")), `class="answer markdown-body"`, "<code>sparck serve</code>", "<table>")
	mustContain(t, e.do("GET", "/static/app.css", nil), ".markdown-body code", ".markdown-body table")
}

// Without this, models write everything in a single paragraph.
func TestTheModelIsToldToSplitALongAnswer(t *testing.T) {
	api := newChatAPI(t, "Así [1].")
	e := newAskEnv(t, ollamaLibrarian(api))

	e.ask(question, "docs")

	mustContain(t, api.sent(t), "Empieza por la respuesta directa", "párrafos cortos o en una lista", "cada uno con su referencia")
}
