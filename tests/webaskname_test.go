package tests

import "testing"

func TestTheAskPageIsNamedAfterTheLibrarian(t *testing.T) {
	body := kitServer(t)("GET", "/ask").Body.String()

	mustContain(t, body, `</svg>Bibliotecario</a><a href="/specs">`,
		`<title>Bibliotecario · Sparck</title>`, `<h1>Bibliotecario</h1></header>`)
}

func TestTheSendButtonStillSaysAsk(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))

	body := e.do("GET", "/ask", nil)

	mustContain(t, body, `class="primary">Preguntar</button>`)
}
