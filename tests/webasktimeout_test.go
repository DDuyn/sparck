package tests

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/dduyn/sparck/internal/library"
)

// slowChat is a fake Ollama that pauses before each part of its reply.
func slowChat(t *testing.T, pause time.Duration, parts ...string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		enc := json.NewEncoder(w)
		for _, part := range parts {
			select {
			case <-r.Context().Done():
				return
			case <-time.After(pause):
			}
			_ = enc.Encode(map[string]any{"message": map[string]any{"content": part}, "done": false})
			w.(http.Flusher).Flush()
		}
		_ = enc.Encode(map[string]any{"done": true})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestALongAnswerIsNotCutWhileTheModelKeepsWriting(t *testing.T) {
	// Ten parts take several times the allowed silence.
	api := slowChat(t, 60*time.Millisecond, "Así ", "se ", "hace ", "todo ", "lo ", "que ", "hay ", "que ", "hacer ", "[1].")
	e := newAskEnv(t, library.LibrarianConfig{Provider: "ollama", Endpoint: api.URL, Model: "m"},
		library.WithAnswerSilence(300*time.Millisecond))

	mustContain(t, e.ask(question, "docs"), "Así se hace", `class="citation"`)
}

func TestAProviderThatGoesSilentFails(t *testing.T) {
	for name, parts := range map[string][]string{"before writing": {"tarde [1]"}, "half way": {"", "tarde [1]"}} {
		t.Run(name, func(t *testing.T) {
			pause := 2 * time.Second
			api := slowChat(t, pause, parts...)
			e := newAskEnv(t, library.LibrarianConfig{Provider: "ollama", Endpoint: api.URL, Model: "m"},
				library.WithAnswerSilence(100*time.Millisecond))

			body := e.ask(question, "docs")

			mustContain(t, body, "Ollama no responde", `role="alert"`)
			mustNotContain(t, body, "tarde")
		})
	}
}
