package web

import (
	"net/http"
	"slices"
)

// El Personaje del Bibliotecario es una preferencia de cada navegador: vive en
// una cookie, no en la configuración.
const characterCookie = "sparck_character"

type character struct{ ID, Name string }

// characters son los Personajes que se pueden elegir; el primero es el de quien
// no ha elegido.
var characters = []character{
	{"raven", "Cuervo"},
	{"mouse", "Ratón de biblioteca"},
	{"owl", "Búho"},
	{"fox", "Zorro"},
	{"turtle", "Tortuga"},
}

func isCharacter(id string) bool {
	return slices.ContainsFunc(characters, func(c character) bool { return c.ID == id })
}

// characterOf es el Personaje elegido en el navegador que hace la petición.
func characterOf(r *http.Request) string {
	if c, err := r.Cookie(characterCookie); err == nil && isCharacter(c.Value) {
		return c.Value
	}
	return characters[0].ID
}
