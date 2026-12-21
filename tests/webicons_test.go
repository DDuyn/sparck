package tests

import (
	"regexp"
	"strings"
	"testing"

	"github.com/dduyn/sparck/internal/library"
)

// icon returns the markup of a decorative icon referencing the sprite.
func icon(name string) string {
	return `<svg class="icon" aria-hidden="true"><use href="#i-` + name + `"/></svg>`
}

func TestLayoutIncludesTheIconSpriteExactlyOnce(t *testing.T) {
	get := kitServer(t)

	for _, path := range []string{"/", "/search?q=zafiro", "/specs", "/doc/kit/constitution.md"} {
		body := get("GET", path).Body.String()
		if n := strings.Count(body, `<symbol id="i-file"`); n != 1 {
			t.Errorf("%s: sprite symbol i-file appears %d times, want 1", path, n)
		}
		mustContain(t, body, `<use href="#i-`)
	}
	// El fragmento de htmx no repite el sprite: ya está en la página.
	frag := get("GET", "/search?q=zafiro", "HX-Request", "true").Body.String()
	mustNotContain(t, frag, `<symbol`)
}

func TestEveryKnownTypeBadgeShowsItsIconAndColourClass(t *testing.T) {
	get := kitServer(t)

	home := get("GET", "/").Body.String()
	mustContain(t, home,
		`<span class="badge badge-spec">`+icon("layers")+`spec</span>`,
		`<span class="badge badge-skill">`+icon("zap")+`skill</span>`,
		`<span class="badge badge-constitution">`+icon("scroll")+`constitution</span>`,
	)
	specs := get("GET", "/specs").Body.String()
	mustContain(t, specs,
		`<span class="badge badge-plan">`+icon("map")+`plan</span>`,
		`<span class="badge badge-tasks">`+icon("tasks")+`tasks</span>`,
		`<span class="badge badge-spec-artifact">`+icon("file")+`spec-artifact</span>`,
	)
	results := get("GET", "/search?q=zafiro&type=plan").Body.String()
	mustContain(t, results, `<span class="badge badge-plan">`+icon("map")+`plan</span>`)
	doc := get("GET", "/doc/kit/specs/001-login/plan.md").Body.String()
	mustContain(t, doc, `<span class="badge badge-plan">`+icon("map")+`plan</span>`)
}

func TestKnownTypesWithoutFixturesMapToTheirOwnIcons(t *testing.T) {
	rules := []library.ClassifyRule{
		{Pattern: "docs/**", Type: "adr"},
		{Pattern: "skills/**", Type: "ticket"},
		{Pattern: "**", Type: "doc"},
	}
	get := serve(t, openSpeckit(t, withRules(rules...)))

	body := get("GET", "/search?q=zafiro").Body.String()

	mustContain(t, body,
		`<span class="badge badge-adr">`+icon("adr")+`adr</span>`,
		`<span class="badge badge-ticket">`+icon("ticket")+`ticket</span>`,
		`<span class="badge badge-doc">`+icon("file")+`doc</span>`,
	)
}

func TestUnknownTypeFallsBackToTheDocIconAndColour(t *testing.T) {
	rules := []library.ClassifyRule{{Pattern: "**", Type: "runbook"}}
	get := serve(t, openSpeckit(t, withRules(rules...)))

	body := get("GET", "/search?q=zafiro").Body.String()

	// La etiqueta sigue siendo el Tipo real; el color y el icono son los de doc.
	mustContain(t, body, `<span class="badge badge-doc">`+icon("file")+`runbook</span>`)
	mustNotContain(t, body, "badge-runbook")
}

func TestSidebarNavigationFiltersAndTreeCarryIcons(t *testing.T) {
	get := kitServer(t)

	sidebar := sidebarOf(t, get("GET", "/doc/kit/specs/001-login/plan.md").Body.String())

	mustContain(t, sidebar,
		`href="/specs">`+icon("layers"), `href="/settings">`+icon("gear"),
		icon("search"), icon("filter"),
		`<summary>`+icon("chevron")+icon("source"), // la Fuente
		icon("folder"),
		icon("map"),                         // el nodo del Tipo plan lleva el icono de su Tipo
		`aria-current="page">`+icon("file"), // el Documento
	)
}

func TestEveryIconIsHiddenFromAssistiveTechnology(t *testing.T) {
	get := kitServer(t)

	svg := regexp.MustCompile(`<svg [^>]*>`)
	for _, path := range []string{"/", "/search?q=zafiro", "/specs", "/settings", "/doc/kit/constitution.md"} {
		body := get("GET", path).Body.String()
		// El sprite y el logo quedan fuera: los iconos de contenido son los que referencian `#i-`.
		for _, m := range regexp.MustCompile(`<svg [^>]*>\s*<use href="#i-[^>]*>`).FindAllString(body, -1) {
			if !strings.Contains(svg.FindString(m), `aria-hidden="true"`) {
				t.Errorf("%s: icon without aria-hidden: %s", path, m)
			}
		}
	}
}
