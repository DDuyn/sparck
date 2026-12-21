package tests

import (
	"regexp"
	"strings"
	"testing"
)

func TestSidebarHasAMenuButtonWithAnAccessibleNameThatControlsTheDrawer(t *testing.T) {
	get := kitServer(t)

	for _, path := range []string{"/", "/search?q=zafiro", "/specs", "/doc/kit/constitution.md"} {
		sidebar := sidebarOf(t, get("GET", path).Body.String())
		start := strings.Index(sidebar, `id="nav-toggle"`)
		if start < 0 {
			t.Fatalf("%s: sidebar has no menu button", path)
		}
		button := sidebar[start : start+strings.Index(sidebar[start:], "</button>")]
		mustContain(t, button, `aria-label="Abrir el menú"`, `aria-controls="sidebar"`, `aria-expanded="false"`)
	}
}

func TestHtmxFragmentsDoNotRepeatTheMenuButton(t *testing.T) {
	body := kitServer(t)("GET", "/specs", "HX-Request", "true").Body.String()

	mustNotContain(t, body, `id="nav-toggle"`)
}

func TestDrawerScriptIsServedFromTheEmbeddedAssetsAndHandlesEscape(t *testing.T) {
	get := kitServer(t)

	mustContain(t, get("GET", "/").Body.String(), `src="/static/drawer.js"`)
	res := get("GET", "/static/drawer.js")
	if res.Code != 200 {
		t.Fatalf("drawer.js: status %d", res.Code)
	}
	if ct := res.Header().Get("Content-Type"); !strings.Contains(ct, "javascript") {
		t.Errorf("drawer.js content type = %q", ct)
	}
	mustContain(t, res.Body.String(), "Escape", "nav-toggle")
}

// withoutJavaScriptTheTreeStaysReachable: the drawer only collapses the sidebar
// once a script has marked the page with the "js" class.
func TestTheDrawerOnlyCollapsesTheSidebarWhenJavaScriptIsRunning(t *testing.T) {
	get := kitServer(t)

	mustContain(t, get("GET", "/").Body.String(), `classList.add("js")`)

	css := get("GET", "/static/app.css").Body.String()
	narrow := mediaBlock(t, css, "@media (max-width: 900px)")
	mustContain(t, narrow, ".js #sidebar", ".js #nav-toggle")
	if regexp.MustCompile(`(^|[,}\s])#nav-toggle\s*\{[^}]*display:\s*(inline|flex|block|grid)`).MatchString(css[:strings.Index(css, "@media (max-width: 900px)")]) {
		t.Error("the menu button must be hidden outside the narrow, JavaScript-enabled layout")
	}
}

func TestReducedMotionDisablesAnimationsAndTransitions(t *testing.T) {
	css := kitServer(t)("GET", "/static/app.css").Body.String()

	block := mediaBlock(t, css, "@media (prefers-reduced-motion: reduce)")
	mustContain(t, block, "animation: none !important", "transition: none !important")
}

func TestEveryInteractiveElementHasAVisibleFocusRing(t *testing.T) {
	css := kitServer(t)("GET", "/static/app.css").Body.String()

	mustContain(t, css, ":focus-visible")
	for _, sel := range []string{"a", "button", "summary", "select", "input", "textarea"} {
		if !regexp.MustCompile(`(^|[,\n]\s*)` + sel + `:focus-visible`).MatchString(css) {
			t.Errorf("no :focus-visible rule for %s", sel)
		}
	}
	mustContain(t, css, "outline: 2px solid var(--accent)")
}

// mediaBlock returns the body of the first at-rule that starts with header.
func mediaBlock(t *testing.T, css, header string) string {
	t.Helper()
	start := strings.Index(css, header)
	if start < 0 {
		t.Fatalf("stylesheet has no %q", header)
	}
	open := start + strings.Index(css[start:], "{")
	depth := 0
	for i := open; i < len(css); i++ {
		switch css[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return css[open+1 : i]
			}
		}
	}
	t.Fatalf("%q is not closed", header)
	return ""
}
