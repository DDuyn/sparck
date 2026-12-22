package tests

import (
	"net/url"
	"strings"
	"testing"
)

// card is the opening markup of the shared card component: a <details> whose
// <summary> is the title, so it folds everywhere, with or without JavaScript.
func card(title string, open bool) string {
	o := `"`
	if open {
		o = `" open`
	}
	return o + `><summary class="card-head"><h2>` + title + `</h2></summary>`
}

// The old one-off containers must be gone: every card is the component.
func mustUseOnlyTheCard(t *testing.T, body string) {
	t.Helper()
	mustContain(t, body, `<details class="card`)
	mustNotContain(t, body, `class="panel`, `class="step-fold"`)
}

func TestSettingsCardsFoldLikeEveryOtherCard(t *testing.T) {
	body := newSettingsEnv(t).do("GET", "/settings", nil).Body.String()
	mustUseOnlyTheCard(t, body)
	mustContain(t, body, card("Carpetas (Fuentes)", true), card("Búsqueda por significado", true))
}

func TestWelcomeAndProviderPagesUseTheSameCard(t *testing.T) {
	e := newSettingsEnv(t)
	welcome := e.do("GET", "/welcome", nil).Body.String()
	mustUseOnlyTheCard(t, welcome)
	mustContain(t, welcome, card("Tu carpeta", true))

	ollama := detail(e, "ollama")
	mustUseOnlyTheCard(t, ollama)
	mustContain(t, ollama, card("Prepáralo", true), card("Conexión", true), card("Modelo", true), card("Guardar y activar", true))

	done := e.do("POST", "/settings/embeddings", url.Values{"provider": {"none"}}).Body.String()
	mustUseOnlyTheCard(t, done)
	if !strings.Contains(done, `Activado</h2></summary>`) {
		t.Error("the done card is a card too")
	}
}

func TestPrepareFoldsOnceThatProviderIsConfigured(t *testing.T) {
	api := ollamaAPI(t)
	e := newSettingsEnv(t)
	mustContain(t, detail(e, "none"), card("Prepáralo", true)) // text only is the default, not a choice made
	e.do("POST", "/settings/embeddings", url.Values{"provider": {"ollama"}, "endpoint": {api.URL}, "model": {"m"}})
	mustContain(t, detail(e, "ollama"), card("Prepáralo", false), card("Conexión", true), card("Modelo", true))
	mustContain(t, detail(e, "openai"), card("Prepáralo", true))
}
