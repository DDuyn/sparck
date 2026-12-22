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
