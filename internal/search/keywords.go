package search

import (
	"slices"
	"strings"
	"unicode"
)

// stopwords son las palabras (en minúsculas y sin tildes) que no dicen de qué
// trata una pregunta, en castellano e inglés.
var stopwords = wordSet(`
a al algo algun alguna ante antes como con contra cual cuales cuando cuanto de del desde donde dos
e el ella ellos en entre era es esa esas ese eso esos esta estan estas este esto estos fue ha hace hacer hago han
hasta hay la las le les lo los mas me mi mis muy no nos o para pero por porque puedo puede pueden que quien
se ser si sin sobre son su sus tambien te tengo tiene tienen todo todos tu tus un una uno unos y ya yo
an and are as at be by can could do does for from has have how i if in is it its my of on or should
so that the their there these this those to was what when where which who why will with would you your`)

func wordSet(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(s) {
		out[w] = true
	}
	return out
}

var unaccent = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u")

// Keywords devuelve las palabras relevantes de una pregunta, en minúsculas y
// sin repetir: todas menos las vacías de significado y las letras sueltas.
func Keywords(question string) []string {
	var out []string
	words := strings.FieldsFunc(strings.ToLower(question), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
	})
	for _, w := range words {
		single := len([]rune(w)) == 1 && !unicode.IsDigit([]rune(w)[0])
		if !single && !stopwords[unaccent.Replace(w)] && !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}
