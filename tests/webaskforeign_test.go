package tests

import (
	"net/url"
	"strings"
	"testing"
)

// foreignMessage is what the page says of a question that is not about the library.
const foreignMessage = "No es un tema de este proyecto"

// consultedHeading opens the list of Fragments the reply was looked for in.
const consultedHeading = "Fragmentos consultados"

func TestAForeignQuestionIsSaidToBeOneInsteadOfTheModelText(t *testing.T) {
	cases := map[string]string{
		"the mark alone":            "PREGUNTA AJENA",
		"written as a sentence":     "**Pregunta ajena.**",
		"with text and a citation":  "PREGUNTA AJENA. El Barça ganó tres a uno [1].",
		"the mark after the answer": "El Barça ganó tres a uno [1].\n\nPREGUNTA AJENA",
	}
	for name, reply := range cases {
		t.Run(name, func(t *testing.T) {
			e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, reply)))
			body := result(t, e.ask(question, ""))
			mustContain(t, body, foreignMessage)
			mustNotContain(t, body, "No lo encuentro", "tres a uno")
			mustHaveOutcome(t, body, "none")
		})
	}
}

// Saying a topic is foreign when it is not would be worse than not finding it.
func TestInDoubtItIsNotFoundAndNotForeign(t *testing.T) {
	cases := map[string]string{
		"only the other mark":                     "NO LO ENCUENTRO",
		"both marks":                              "PREGUNTA AJENA. NO LO ENCUENTRO",
		"both marks, one in words":                "PREGUNTA AJENA. Además, no lo encuentro.",
		"the foreign one in words":                "No lo encuentro: es una PREGUNTA AJENA.",
		"neither a mark nor a citation":           "El Barça ganó tres a uno.",
		"the words of the mark inside a sentence": "Una pregunta ajena se rechaza.",
	}
	for name, reply := range cases {
		t.Run(name, func(t *testing.T) {
			e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, reply)))
			body := result(t, e.ask(question, ""))
			mustContain(t, body, "No lo encuentro")
			mustNotContain(t, body, foreignMessage)
		})
	}
}

func TestAStreamedForeignQuestionShowsNoModelText(t *testing.T) {
	e, api := gatedEnv(t, "ollama")
	s := e.stream(question)
	s.next()
	api.write(t, "Gana el Barça [1]. ")
	mustContain(t, s.next().Result, "Gana")
	api.write(t, "PREGUNTA AJENA")
	writing := s.next().Result
	mustNotContain(t, writing, "Gana", foreignMessage) // not decided until the end
	close(api.parts)

	last, _ := s.rest()

	mustContain(t, last.Result, foreignMessage)
	mustNotContain(t, last.Result, "Gana", "No lo encuentro")
	mustHaveOutcome(t, last.Result, "none")
}

func TestAForeignQuestionListsNoConsultedFragments(t *testing.T) {
	api := newChatAPI(t, "")
	api.replies = []string{"PREGUNTA AJENA", "NO LO ENCUENTRO"}
	e := newAskEnv(t, ollamaLibrarian(api))

	page := e.ask(question, "docs")
	reopened := e.do("POST", "/ask", url.Values{"question": {""}, "turn": turns(page)})

	for _, body := range []string{page, reopened} {
		mustContain(t, result(t, body), foreignMessage)
		mustNotContain(t, result(t, body), consultedHeading)
	}
	// Not finding it is about the library: where it was looked for still helps.
	mustContain(t, result(t, e.ask(question, "docs")), consultedHeading)
}

// Until there is an Answer the question may still turn out to be foreign.
func TestTheConsultedFragmentsWaitForTheAnswer(t *testing.T) {
	e, api := gatedEnv(t, "ollama")
	s := e.stream(question)
	mustNotContain(t, s.next().Result, consultedHeading)
	api.write(t, "Descarga el binario [1]. ")
	mustContain(t, s.next().Result, consultedHeading)
	close(api.parts)
	last, _ := s.rest()
	mustContain(t, last.Result, consultedHeading)

	e, api = gatedEnv(t, "ollama")
	s = e.stream(question)
	api.write(t, "PREGUNTA AJENA")
	close(api.parts)
	last, seen := s.rest()
	mustContain(t, last.Result, foreignMessage)
	mustNotContain(t, seen, consultedHeading)
}

func TestTheConversationKeepsWhichQuestionsWereForeign(t *testing.T) {
	const unrelated = "¿Quién ganó?"
	api := newChatAPI(t, "")
	api.replies = []string{"PREGUNTA AJENA", "quién ganó instalando Sparck", "NO LO ENCUENTRO"}
	e := newAskEnv(t, ollamaLibrarian(api))

	second := e.followUp(e.ask(question, "docs"), unrelated, "docs")
	// The page painted again with what the browser carries, asking nothing.
	reopened := e.do("POST", "/ask", url.Values{"question": {""}, "turn": turns(second)})

	for _, page := range []string{second, reopened} {
		first, latest, ok := strings.Cut(result(t, page), unrelated)
		if !ok {
			t.Fatalf("the page has no follow-up\n%s", page)
		}
		mustContain(t, first, foreignMessage)
		mustContain(t, latest, "No lo encuentro")
		mustNotContain(t, latest, foreignMessage)
	}
}

func TestTheModelIsToldWhenToUseEachMark(t *testing.T) {
	api := newChatAPI(t, "Así [1].")
	e := newAskEnv(t, ollamaLibrarian(api))

	e.ask(question, "docs")

	mustContain(t, api.sent(t),
		"trata de lo mismo que los fragmentos pero la respuesta no está en ellos, responde exactamente: NO LO ENCUENTRO",
		"no tiene nada que ver con lo que tratan los fragmentos, responde exactamente: PREGUNTA AJENA",
		"Una pregunta que nombra algo que aparece en los fragmentos nunca es ajena",
		"También si la pregunta nombra algo que aparece en ellos junto a otra cosa que no aparece",
		"Ante la duda, responde NO LO ENCUENTRO")
}
