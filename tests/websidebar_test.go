package tests

import (
	"net/http"
	"strings"
	"testing"
)

// sidebarOf returns the markup of the sidebar of a full page, or fails the test
// if the page has none.
func sidebarOf(t *testing.T, body string) string {
	t.Helper()
	start := strings.Index(body, `<aside id="sidebar"`)
	if start < 0 {
		t.Fatalf("page has no sidebar:\n%s", body)
	}
	end := strings.Index(body[start:], "</aside>")
	if end < 0 {
		t.Fatalf("sidebar is not closed:\n%s", body[start:])
	}
	return body[start : start+end]
}

func TestEveryFullPageHasTheSidebarWithBrandSearchFiltersNavAndTree(t *testing.T) {
	get := kitServer(t)

	for _, path := range []string{"/", "/search?q=zafiro", "/specs", "/settings", "/no-existe", "/doc/kit/constitution.md"} {
		sidebar := sidebarOf(t, get("GET", path).Body.String())
		mustContain(t, sidebar,
			`class="brand"`, "tu biblioteca, con chispa",
			`id="searchform"`, `id="q"`,
			`<details class="filters"`, `<select name="source">`,
			`href="/specs"`, `href="/settings"`,
			`id="tree"`, `<nav class="tree">`,
		)
	}
}

func TestSidebarFooterHoldsTheIndexStatusTheVersionAndTheThemeToggle(t *testing.T) {
	get := kitServer(t)

	body := get("GET", "/").Body.String()

	sidebar := sidebarOf(t, body)
	foot := sidebar[strings.Index(sidebar, `<footer class="sidebar-foot"`):]
	mustContain(t, foot,
		`id="status-slot"`, `hx-get="/status"`, // sigue refrescándose: el parcial se pide al cargar y luego cada pocos segundos
		`class="version"`,
		`id="theme-toggle"`, `aria-label=`,
	)
	if n := strings.Count(body, `id="theme-toggle"`); n != 1 {
		t.Errorf("theme toggle appears %d times, want 1", n)
	}
}

func TestStatusPartialStillPollsItself(t *testing.T) {
	body := kitServer(t)("GET", "/status").Body.String()

	mustContain(t, body, `hx-get="/status"`, "every 4s")
}

func TestHtmxFragmentsOfAnyRouteDoNotRepeatTheSidebar(t *testing.T) {
	get := kitServer(t)

	for _, path := range []string{"/", "/search?q=zafiro", "/specs", "/settings", "/no-existe", "/doc/kit/constitution.md"} {
		rec := get("GET", path, "HX-Request", "true")
		mustNotContain(t, rec.Body.String(), `id="sidebar"`, `id="searchform"`, `id="theme-toggle"`, `class="version"`, "<html")
		if rec.Code != http.StatusOK && rec.Code != http.StatusNotFound {
			t.Errorf("%s: status = %d", path, rec.Code)
		}
	}
}

func TestFiltersUnfoldInsideTheSidebarAndStayOpenWhileActive(t *testing.T) {
	get := kitServer(t)

	active := sidebarOf(t, get("GET", "/search?q=zafiro&type=plan").Body.String())
	idle := sidebarOf(t, get("GET", "/search?q=zafiro").Body.String())

	mustContain(t, active, `<details class="filters" open>`)
	mustContain(t, idle, `<details class="filters">`)
	mustNotContain(t, idle, `<details class="filters" open>`)
}

func TestSearchAndNavigationWorkWithoutJavaScript(t *testing.T) {
	body := kitServer(t)("GET", "/").Body.String()

	sidebar := sidebarOf(t, body)
	mustContain(t, sidebar,
		`<form id="searchform" role="search" action="/search" method="get"`, // un GET normal
		`name="q"`,
		`<a href="/specs"`, `<a href="/settings"`, `<a class="brand" href="/"`,
	)
}
