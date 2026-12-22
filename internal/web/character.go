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

// chooseCharacter recuerda en el navegador el Personaje elegido durante un año.
func (s *server) chooseCharacter(w http.ResponseWriter, r *http.Request) {
	id := r.PostFormValue("character")
	if !isCharacter(id) {
		http.Error(w, "personaje desconocido", http.StatusUnprocessableEntity)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: characterCookie, Value: id, Path: "/", MaxAge: 365 * 24 * 60 * 60, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	if isPartial(r) {
		s.renderPartial(w, "character-chosen", id)
		return
	}
	http.Redirect(w, r, "/settings", http.StatusSeeOther)
}
