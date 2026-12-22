package search

import (
	"slices"
	"testing"
)

func TestKeywords(t *testing.T) {
	cases := map[string][]string{
		"¿Cómo puedo instalar Sparck en mi ordenador?": {"instalar", "sparck", "ordenador"},
		"How do I set api_key_env?":                    {"set", "api", "key", "env"},
		"¿Qué es el ADR 3, el adr?":                    {"adr", "3"},
		"¿Y cómo es eso?":                              nil,
		"":                                             nil,
	}
	for question, want := range cases {
		if got := Keywords(question); !slices.Equal(got, want) {
			t.Errorf("Keywords(%q) = %q, want %q", question, got, want)
		}
	}
}
