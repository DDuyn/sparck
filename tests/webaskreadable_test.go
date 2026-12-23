package tests

import "testing"

// The styles of the reader (code, tables, quotes) hang from this class.
func TestTheAnswerIsStyledLikeADocument(t *testing.T) {
	const reply = "Usa `sparck serve` [1].\n\n| a | b |\n|---|---|\n| 1 | 2 |"
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, reply)))

	mustContain(t, result(t, e.ask(question, "docs")), `class="answer markdown-body"`, "<code>sparck serve</code>", "<table>")
	mustContain(t, e.do("GET", "/static/app.css", nil), ".markdown-body code", ".markdown-body table")
}
