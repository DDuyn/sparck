package tests

import (
	"encoding/base64"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var outcomeMark = regexp.MustCompile(`data-outcome="([^"]*)"`)

// mustHaveOutcome checks the outcomes marked in body, in order.
func mustHaveOutcome(t *testing.T, body string, want ...string) {
	t.Helper()
	var got []string
	for _, m := range outcomeMark.FindAllStringSubmatch(body, -1) {
		got = append(got, m[1])
	}
	if !slices.Equal(got, want) {
		t.Errorf("outcomes %q, want %q\n%s", got, want, body)
	}
}

func TestAnAnswerWithCitationsIsMarkedAsFound(t *testing.T) {
	const reply = "Descarga el binario [1]."
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, reply)))
	mustHaveOutcome(t, e.ask(question, "docs"), "found")

	streamed, api := gatedEnv(t, "ollama")
	s := streamed.stream(question)
	api.write(t, reply)
	close(api.parts)
	last, _ := s.rest()
	mustHaveOutcome(t, last.Result, "found")
}

func TestNotFindingItIsMarkedAsNone(t *testing.T) {
	const reply = "No lo encuentro."
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, reply)))
	mustHaveOutcome(t, e.ask(question, "docs"), "none")

	streamed, api := gatedEnv(t, "ollama")
	s := streamed.stream(question)
	api.write(t, reply)
	close(api.parts)
	last, _ := s.rest()
	mustHaveOutcome(t, last.Result, "none")
}

func TestAProviderFailureIsMarkedAsFailed(t *testing.T) {
	api := newChatAPI(t, "")
	api.status = http.StatusInternalServerError
	e := newAskEnv(t, ollamaLibrarian(api))
	mustHaveOutcome(t, e.ask(question, "docs"), "failed")

	// Half way, what was written is kept and the question still failed.
	streamed, gated := gatedEnv(t, "ollama")
	s := streamed.stream(question)
	gated.write(t, "Descarga el binario [1].")
	gated.write(t, breakReply)
	last, _ := s.rest()
	mustContain(t, last.Result, "Descarga el binario")
	mustHaveOutcome(t, last.Result, "failed")
}

func TestAStoppedQuestionOfTheConversationIsMarkedAsInterrupted(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))
	// What the page's script keeps of a question the reader stopped.
	turn := base64.StdEncoding.EncodeToString([]byte(`{"q":"` + question + `","stopped":true}`))

	page := e.do("POST", "/ask", url.Values{"question": {""}, "turn": {turn}})

	mustHaveOutcome(t, page, "interrupted")
}

func TestNoOutcomeIsSentWhileTheAnswerIsBeingWritten(t *testing.T) {
	e, api := gatedEnv(t, "ollama")
	s := e.stream(question)

	mustHaveOutcome(t, s.next().Result) // only the Fragments
	api.write(t, "Descarga el binario [1]. ")
	mustHaveOutcome(t, s.next().Result)
	api.write(t, "Y ejecútalo.")
	mustHaveOutcome(t, s.next().Result)
	close(api.parts)
	last, _ := s.rest()
	mustHaveOutcome(t, last.Result, "found")
}

func TestTheStylesheetGivesEveryCharacterTheFourStates(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))
	css := e.do("GET", "/static/app.css", nil)

	// Idle is the drawing as it is; the others are set on the root element, which
	// htmx does not replace.
	for _, state := range []string{"searching", "found", "none"} {
		mustContain(t, css, `[data-librarian="`+state+`"]`)
	}
	// The rules act on pieces that all five drawings must have.
	picker := e.do("GET", "/settings", nil)
	_, picker, _ = strings.Cut(picker, `id="character-picker"`)
	picker, _, _ = strings.Cut(picker, `</form>`)
	drawings := strings.Split(picker, `data-character="`)[1:]
	if len(drawings) != 5 {
		t.Fatalf("%d drawings in the picker, want 5", len(drawings))
	}
	for _, piece := range []string{"eyes-open", "pupils", "sleepy", "happy", "page-leaf"} {
		mustContain(t, css, "."+piece)
		for _, d := range drawings {
			mustContain(t, d, `class="`+piece+`"`)
		}
	}
	// The greeting is as specific as a state and comes later: it wins over one.
	mustContain(t, css, "html .librarian-button[data-greeting] .character")
	// An outcome waiting for the panel is not shown on /ask, another conversation.
	mustContain(t, css, ":where(html:not([data-librarian-held])) .page-head")
	// With reduced motion nothing moves; the face still changes.
	mustContain(t, css, "@media (prefers-reduced-motion: reduce)", "animation: none !important")
}
