package tests

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestThemeToggleHasAnAccessibleNameAndBothSunAndMoonIcons(t *testing.T) {
	body := readerServer(t)("GET", "/").Body.String()

	start := strings.Index(body, `id="theme-toggle"`)
	if start < 0 {
		t.Fatal("page has no theme toggle")
	}
	button := body[start : start+strings.Index(body[start:], "</button>")]
	mustContain(t, button, `aria-label="Cambiar entre modo claro y oscuro"`, `i-sun`, `i-moon`)
}

func TestStylesheetShowsTheSunInDarkAndTheMoonInLight(t *testing.T) {
	css := readerServer(t)("GET", "/static/app.css").Body.String()

	mustContain(t, css, `.theme-toggle .icon-sun`, `.theme-toggle .icon-moon`)
}

// cssBlock returns the declarations of the first rule whose selector is exactly sel.
func cssBlock(t *testing.T, css, sel string) string {
	t.Helper()
	i := strings.Index(css, sel+" {")
	if i < 0 {
		t.Fatalf("stylesheet has no rule %q", sel)
	}
	rest := css[i+len(sel)+2:]
	return rest[:strings.Index(rest, "}")]
}

var colorVar = regexp.MustCompile(`(--[a-z0-9-]+):\s*(#[0-9a-fA-F]{6})`)

func paletteOf(block string) map[string]string {
	p := map[string]string{}
	for _, m := range colorVar.FindAllStringSubmatch(block, -1) {
		p[m[1]] = m[2]
	}
	return p
}

func luminance(hex string) float64 {
	ch := func(s string) float64 {
		v, _ := strconv.ParseUint(s, 16, 8)
		c := float64(v) / 255
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(hex[1:3]) + 0.7152*ch(hex[3:5]) + 0.0722*ch(hex[5:7])
}

func contrast(a, b string) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func TestNormalTextMeetsAAContrastInBothThemes(t *testing.T) {
	css := readerServer(t)("GET", "/static/app.css").Body.String()

	light := paletteOf(cssBlock(t, css, ":root"))
	dark := paletteOf(cssBlock(t, css, `:root[data-theme="dark"]`))
	system := paletteOf(cssBlock(t, css, `:root:not([data-theme="light"])`))
	for k, v := range dark {
		if system[k] != v {
			t.Errorf("system dark palette differs from the chosen dark one at %s: %s vs %s", k, system[k], v)
		}
	}

	surfaces := []string{"--bg", "--bg-soft", "--card"}
	texts := []string{"--fg", "--muted", "--accent", "--t-constitution", "--t-spec", "--t-plan", "--t-skill", "--t-adr", "--t-ticket", "--t-doc", "--danger", "--ok", "--warn"}
	pairs := [][2]string{
		{"--on-accent", "--accent"},
		{"--fg", "--accent-soft"},
		{"--fg", "--code-bg"},
		{"--fg", "--mark-bg"},
		{"--accent", "--accent-soft"},
		{"--notice-warn-fg", "--notice-warn-bg"},
		{"--notice-ok-fg", "--notice-ok-bg"},
	}
	for _, s := range surfaces {
		for _, x := range texts {
			pairs = append(pairs, [2]string{x, s})
		}
	}

	for name, p := range map[string]map[string]string{"light": light, "dark": dark} {
		for _, pr := range pairs {
			fg, bg := p[pr[0]], p[pr[1]]
			if fg == "" || bg == "" {
				t.Errorf("%s: %s or %s is not defined", name, pr[0], pr[1])
				continue
			}
			if c := contrast(fg, bg); c < 4.5 {
				t.Errorf("%s: %s (%s) on %s (%s) has contrast %.2f, want >= 4.5", name, pr[0], fg, pr[1], bg, c)
			}
		}
	}
}
