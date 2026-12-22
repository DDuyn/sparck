package tests

import (
	"net/url"
	"testing"
)

func fold(title string, open bool) string {
	o := ""
	if open {
		o = " open"
	}
	return `<details class="step-fold"` + o + `><summary><h2>` + title + `</h2></summary>`
}

func TestEveryStepFoldsAndAllStartOpenTheFirstTime(t *testing.T) {
	e := newSettingsEnv(t)
	mustContain(t, detail(e, "ollama"), fold("Prepáralo", true), fold("Conexión", true), fold("Modelo", true), fold("Guardar y activar", true))
	mustContain(t, detail(e, "none"), fold("Prepáralo", true)) // text only is the default, not a choice made
}

func TestPrepareFoldsOnceThatProviderIsConfigured(t *testing.T) {
	api := ollamaAPI(t)
	e := newSettingsEnv(t)
	e.do("POST", "/settings/embeddings", url.Values{"provider": {"ollama"}, "endpoint": {api.URL}, "model": {"m"}})
	body := detail(e, "ollama")
	mustContain(t, body, fold("Prepáralo", false), fold("Conexión", true), fold("Modelo", true))
	mustContain(t, detail(e, "openai"), fold("Prepáralo", true))
}
