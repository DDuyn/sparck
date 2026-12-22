package tests

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dduyn/sparck/internal/library"
)

// drawing is how a page marks the drawing of a character.
func drawing(id string) string { return `data-character="` + id + `"` }

// mustDraw checks that body has exactly n drawings of the character and none of
// any other.
func mustDraw(t *testing.T, body, id string, n int) {
	t.Helper()
	if got, all := strings.Count(body, drawing(id)), strings.Count(body, `data-character="`); got != n || all != n {
		t.Errorf("%d drawings of %q and %d in all, want %d of it and no other\n%s", got, id, all, n, body)
	}
}

func TestWithoutAChoiceEveryPageShowsTheRaven(t *testing.T) {
	get := kitServer(t)

	for _, cookie := range []string{"", "sparck_character=dragon"} {
		// The floating button and the header of the panel.
		for _, path := range []string{"/", "/doc/kit/constitution.md", "/specs", "/nowhere"} {
			mustDraw(t, get("GET", path, "Cookie", cookie).Body.String(), "raven", 2)
		}
		// Plus the header of the page itself.
		mustDraw(t, get("GET", "/ask", "Cookie", cookie).Body.String(), "raven", 3)
	}
}

const characterRoute = "/settings/librarian/character"

func chooseCharacter(e *settingsEnv, id string, headers ...string) *httptest.ResponseRecorder {
	return e.do("POST", characterRoute, url.Values{"character": {id}}, headers...)
}

func TestChoosingACharacterIsRememberedByTheBrowserForAYear(t *testing.T) {
	e := newSettingsEnv(t, library.SourceConfig{Name: "p", Path: docsDir(t, map[string]string{"a.md": "# A\n"})})

	for _, id := range []string{"raven", "mouse", "owl", "fox", "turtle"} {
		rec := chooseCharacter(e, id)

		cookies := rec.Result().Cookies()
		if len(cookies) != 1 {
			t.Fatalf("%s: %d cookies, want 1", id, len(cookies))
		}
		c := cookies[0]
		if c.Value != id || c.Path != "/" || c.MaxAge != 365*24*60*60 || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode {
			t.Errorf("%s: cookie %+v", id, c)
		}
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/settings" {
			t.Errorf("%s: status %d, Location %q; want 303 to /settings", id, rec.Code, rec.Header().Get("Location"))
		}
		chosen := []string{"Cookie", c.Name + "=" + c.Value}
		mustDraw(t, e.do("GET", "/", nil, chosen...).Body.String(), id, 2)
		mustDraw(t, e.do("GET", "/ask", nil, chosen...).Body.String(), id, 3)
	}
}

func TestAnInvalidCharacterOrAForeignOriginChangesNothing(t *testing.T) {
	e := newSettingsEnv(t)

	for name, tc := range map[string]struct {
		id, origin string
		status     int
	}{
		"unknown":        {"dragon", "http://" + testAddr, http.StatusUnprocessableEntity},
		"empty":          {"", "http://" + testAddr, http.StatusUnprocessableEntity},
		"foreign origin": {"fox", "http://evil.example", http.StatusForbidden},
	} {
		rec := chooseCharacter(e, tc.id, "Origin", tc.origin)

		if rec.Code != tc.status || len(rec.Result().Cookies()) != 0 {
			t.Errorf("%s: status %d, cookies %v; want %d and none", name, rec.Code, rec.Result().Cookies(), tc.status)
		}
	}
}

// picker returns the character picker of a settings page.
func picker(t *testing.T, body string) string {
	t.Helper()
	_, after, ok := strings.Cut(body, `id="character-picker"`)
	inside, _, closed := strings.Cut(after, "</form>")
	if !ok || !closed {
		t.Fatalf("there is no character picker\n%s", body)
	}
	return inside
}

func mustBeChecked(t *testing.T, picker, id string) {
	t.Helper()
	mustContain(t, picker, `value="`+id+`" checked`)
	if n := strings.Count(picker, " checked"); n != 1 {
		t.Errorf("%d options checked, want 1\n%s", n, picker)
	}
}

func TestSettingsOffersTheFiveCharactersAsRadiosEvenWithoutProvider(t *testing.T) {
	e := newSettingsEnv(t)

	p := picker(t, e.do("GET", "/settings", nil).Body.String())

	mustContain(t, p, `action="`+characterRoute+`"`, `method="post"`, "<fieldset", "<legend>",
		"Cuervo", "Ratón de biblioteca", "Búho", "Zorro", "Tortuga",
		`<button type="submit" class="primary character-save">Guardar</button>`)
	for _, id := range []string{"raven", "mouse", "owl", "fox", "turtle"} {
		mustContain(t, p, `type="radio" id="character-`+id+`" name="character" value="`+id+`"`, drawing(id))
	}
	mustBeChecked(t, p, "raven")
	mustBeChecked(t, picker(t, e.do("GET", "/settings", nil, "Cookie", "sparck_character=fox").Body.String()), "fox")
}

func TestChoosingWithHtmxUpdatesThePickerTheButtonAndThePanelHeader(t *testing.T) {
	e := newSettingsEnv(t)
	page := e.do("GET", "/settings", nil).Body.String()
	// The picker sends itself on every choice, and the targets of the swaps exist.
	mustContain(t, page, `hx-post="`+characterRoute+`"`, `hx-trigger="change, submit"`, `hx-target="this"`,
		`id="librarian-button"`, `id="ask-panel-character"`)

	rec := chooseCharacter(e, "turtle", "HX-Request", "true")

	body := rec.Body.String()
	if rec.Code != http.StatusOK || len(rec.Result().Cookies()) != 1 {
		t.Fatalf("status %d, cookies %v; want 200 and the cookie", rec.Code, rec.Result().Cookies())
	}
	mustBeChecked(t, picker(t, body), "turtle")
	mustContain(t, body, `hx-swap-oob="innerHTML:#librarian-button"`, `hx-swap-oob="innerHTML:#ask-panel-character"`)
	// The button, the panel header and the five options; nothing of the panel body.
	if n := strings.Count(body, drawing("turtle")); n != 3 {
		t.Errorf("%d drawings of the turtle, want 3\n%s", n, body)
	}
	mustNotContain(t, body, "<html", `id="page"`, "ask-panel-body")
}

func TestChoosingACharacterDoesNotTouchTheConfigFile(t *testing.T) {
	e := newSettingsEnv(t)
	const yaml = "# Shared with the team.\nsources: []\n"
	writeFile(t, filepath.Dir(e.cfgPath), filepath.Base(e.cfgPath), yaml)

	chooseCharacter(e, "mouse")
	chooseCharacter(e, "owl", "HX-Request", "true")

	got, err := os.ReadFile(e.cfgPath)
	if err != nil || string(got) != yaml {
		t.Errorf("config file = %q, %v; want it untouched", got, err)
	}
}

func TestDrawingsAreDecorativeAndTheTextsStillSayLibrarian(t *testing.T) {
	body := newSettingsEnv(t).do("GET", "/settings", nil, "Cookie", "sparck_character=fox").Body.String()

	for _, svg := range strings.Split(body, `<svg class="character"`)[1:] {
		if tag, _, _ := strings.Cut(svg, ">"); !strings.Contains(tag, `aria-hidden="true"`) {
			t.Errorf("a drawing is not hidden from screen readers: %s", tag)
		}
	}
	mustContain(t, body, `aria-label="Preguntar al Bibliotecario"`, `<h2 id="ask-panel-title">Bibliotecario</h2>`)
}
