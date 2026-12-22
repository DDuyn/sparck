package tests

import "testing"

// foreignMessage is what the page says of a question that is not about the library.
const foreignMessage = "No es un tema de este proyecto"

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
