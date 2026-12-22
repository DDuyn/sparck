package tests

import (
	"strings"
	"testing"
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
