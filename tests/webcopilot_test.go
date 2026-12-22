package tests

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/dduyn/sparck/internal/library"
)

var copilotLibrarian = library.LibrarianConfig{Provider: "copilot", Model: "auto"}

func TestCopilotAnswersWithCitationsAndLeavesNothingRunning(t *testing.T) {
	fake := newFakeCopilot(t, copilotScript{Chunks: []string{"Descarga el ", "binario [1]."}})
	e := newAskEnv(t, copilotLibrarian)

	body := e.ask(question, "")

	mustContain(t, body, "Responde auto (GitHub Copilot)")
	mustContain(t, result(t, body), "Descarga el binario", `href="/doc/docs/guia.md#`)
	if len(fake.calls("runtime.shutdown")) != 1 {
		t.Error("the program must be asked to end, not killed")
	}
	if fake.running() {
		t.Error("the program must end with the answer")
	}
}

func TestAnOlderCopilotAnswersToo(t *testing.T) {
	newFakeCopilot(t, copilotScript{Legacy: true, Chunks: []string{"Descarga el binario [1]."}})

	body := newAskEnv(t, copilotLibrarian).ask(question, "")

	mustContain(t, result(t, body), "Descarga el binario")
}

func TestCopilotGetsNoToolsNoPermissionsAndAnEmptyFolder(t *testing.T) {
	fake := newFakeCopilot(t, copilotScript{Chunks: []string{"Descarga el binario [1]."}})
	e := newAskEnv(t, copilotLibrarian)

	e.ask(question, "")

	created := fake.calls("session.create")
	if len(created) != 1 {
		t.Fatalf("sessions = %d, want 1", len(created))
	}
	var p struct {
		Model, ConfigDirectory string
		SystemMessage          struct{ Mode, Content string }
		EnableConfigDiscovery  *bool
		Tools                  struct{ AvailableTools *[]string }
		Skills                 struct{ Enabled *bool }
		Hooks                  struct{ EnableRepositoryHooks, EnableHostHooks *bool }
		Git                    struct{ EnableHostGitOperations *bool }
		State                  struct{ EnableCrossSessionStore *bool }
		Github                 struct{ TelemetryEnabled *bool }
	}
	if err := json.Unmarshal(created[0].Params, &p); err != nil {
		t.Fatal(err)
	}
	if p.Tools.AvailableTools == nil || len(*p.Tools.AvailableTools) != 0 {
		t.Errorf("available tools = %v, want an explicit empty list", p.Tools.AvailableTools)
	}
	if p.Model != "auto" || p.SystemMessage.Mode != "replace" || !strings.Contains(p.SystemMessage.Content, "bibliotecario") {
		t.Errorf("session = %+v", p)
	}
	for name, v := range map[string]*bool{"config discovery": p.EnableConfigDiscovery, "skills": p.Skills.Enabled, "repository hooks": p.Hooks.EnableRepositoryHooks,
		"host hooks": p.Hooks.EnableHostHooks, "git": p.Git.EnableHostGitOperations, "session store": p.State.EnableCrossSessionStore, "telemetry": p.Github.TelemetryEnabled} {
		if v == nil || *v {
			t.Errorf("%s must be turned off", name)
		}
	}
	// On macOS the temporary folder is behind a symlink.
	if p.ConfigDirectory == "" || !strings.HasSuffix(created[0].Dir, p.ConfigDirectory) {
		t.Errorf("the program runs in %q with its state in %q, want the same temporary folder", created[0].Dir, p.ConfigDirectory)
	}
	if _, err := os.Stat(p.ConfigDirectory); !os.IsNotExist(err) {
		t.Errorf("the temporary folder is still there: %v", err)
	}
	sent := string(fake.calls("session.sendAndWait")[0].Params)
	mustContain(t, sent, "Descarga el binario y ejec", "instalar Sparck")
	if len(fake.calls("session.delete")) != 1 {
		t.Error("the session must be deleted")
	}
}

func TestCopilotFailuresShowTheirCauseAndNeverTheirText(t *testing.T) {
	cited := []string{"Descarga el binario [1]. "}
	cases := map[string]struct {
		script copilotScript
		want   string
	}{
		"signed out":     {copilotScript{SignedOut: true}, "/login"},
		"no access":      {copilotScript{ErrorType: "authorization"}, "/login"},
		"quota":          {copilotScript{ErrorType: "quota"}, "límite de tu plan"},
		"unknown model":  {copilotScript{CreateError: "Model auto is not available: secret provider detail"}, "Elige otro modelo"},
		"dies half way":  {copilotScript{Chunks: cited, Dies: true}, "no responde"},
		"fails half way": {copilotScript{Chunks: cited, ErrorType: "quota"}, "límite de tu plan"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			fake := newFakeCopilot(t, c.script)
			body := newAskEnv(t, copilotLibrarian).ask(question, "")
			mustContain(t, body, `role="alert"`, c.want)
			mustNotContain(t, body, "secret provider detail")
			if fake.running() {
				t.Error("the program must not outlive the failure")
			}
		})
	}
}

func TestWithoutCopilotInstalledItSaysHowToInstallIt(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("COPILOT_CLI_PATH", "")

	mustContain(t, newAskEnv(t, copilotLibrarian).ask(question, ""), `role="alert"`, "Copilot no está instalado o no responde")
}

func TestASilentCopilotIsGivenUp(t *testing.T) {
	fake := newFakeCopilot(t, copilotScript{Hangs: true})
	e := newAskEnv(t, copilotLibrarian, library.WithAnswerSilence(300*time.Millisecond))

	mustContain(t, e.ask(question, ""), `role="alert"`, "no responde")
	if fake.running() {
		t.Error("the program must be stopped")
	}
}

func TestCopilotIsOfferedToTheLibrarianOnly(t *testing.T) {
	e := newSettingsEnv(t)
	mustContain(t, e.do("GET", "/settings/librarian", nil).Body.String(), `href="/settings/librarian/copilot"`, "GitHub Copilot")
	mustNotContain(t, e.do("GET", "/settings/embeddings", nil).Body.String(), "opilot")
	if rec := e.do("GET", "/settings/embeddings/copilot", nil); rec.Code != http.StatusNotFound {
		t.Errorf("embeddings detail: status = %d, want 404", rec.Code)
	}
	rec := e.do("POST", "/settings/embeddings", url.Values{"provider": {"copilot"}, "model": {"auto"}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("embeddings save: status = %d, want 422", rec.Code)
	}
	cfg := library.Config{Index: library.IndexConfig{Path: t.TempDir() + "/i.db"}, Embeddings: library.EmbeddingsConfig{Provider: "copilot", Model: "auto"}}
	if lib, err := library.Open(cfg); err == nil {
		lib.Close()
		t.Error("a YAML with Copilot for the embeddings must not open")
	}
}

func TestCopilotDetailExplainsTheSetupAndWaitsToBeChecked(t *testing.T) {
	e := newSettingsEnv(t)
	body := librarianDetail(e, "copilot")

	mustContain(t, body, "/login", `data-copy="copilot"`, "Este Proveedor no está en tu equipo: "+sentAway,
		`hx-post="/settings/librarian/check"`, "Recomendado: <strong>auto</strong>")
	// Opening the page must not start a program.
	mustNotContain(t, body, `hx-trigger="load" hx-swap="outerHTML"></span></p>`, `name="api_key"`, `name="endpoint"`)
}

func TestCheckingCopilotListsItsModelsAndSavingItWorks(t *testing.T) {
	newFakeCopilot(t, copilotScript{Models: []string{"gpt-5", "claude-sonnet-4.5"}})
	e := newSettingsEnv(t)

	body := librarianCheck(e, librarianForm("copilot", "", ""))
	mustContain(t, body, "El Proveedor responde.", `value="auto" checked`, `value="claude-sonnet-4.5"`, `value="gpt-5"`)

	if rec := e.do("POST", "/settings/librarian", librarianForm("copilot", "", "gpt-5")); rec.Code != http.StatusOK {
		t.Fatalf("save: status = %d: %s", rec.Code, rec.Body)
	}
	if got := savedConfig(t, e.cfgPath).Librarian; got != (library.LibrarianConfig{Provider: "copilot", Model: "gpt-5"}) {
		t.Errorf("saved = %+v", got)
	}
}

func TestCheckingCopilotWhenSignedOutAsksToSignIn(t *testing.T) {
	newFakeCopilot(t, copilotScript{SignedOut: true})
	body := librarianCheck(newSettingsEnv(t), librarianForm("copilot", "", ""))
	mustContain(t, body, "/login")
	mustNotContain(t, body, "la clave")
}
