package tests

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/dduyn/sparck/internal/library"
	"github.com/dduyn/sparck/internal/web"
)

// chatAPI is a fake generation Provider speaking both Ollama (/api/chat) and
// OpenAI (/chat/completions) streaming.
type chatAPI struct {
	*httptest.Server
	mu     sync.Mutex
	reply  string
	status int    // non-zero: every request fails with it
	body   string // raw response body, overrides reply
	calls  []map[string]any
	auths  []string

	replies  []string // if set, the reply to each call, in order
	failCall int      // if set, that call (from 1) fails
}

func newChatAPI(t *testing.T, reply string) *chatAPI {
	t.Helper()
	c := &chatAPI{reply: reply}
	c.Server = httptest.NewServer(http.HandlerFunc(c.serve))
	t.Cleanup(c.Close)
	return c
}

func (c *chatAPI) serve(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var req map[string]any
	_ = json.Unmarshal(raw, &req)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls = append(c.calls, req)
	c.auths = append(c.auths, r.Header.Get("Authorization"))
	status, reply := c.status, c.reply
	if n := len(c.calls); n <= len(c.replies) {
		reply = c.replies[n-1]
	}
	if c.failCall == len(c.calls) {
		status = http.StatusInternalServerError
	}
	if status != 0 {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, "secret provider detail "+r.Header.Get("Authorization")+string(raw))
		return
	}
	if c.body != "" {
		_, _ = io.WriteString(w, c.body)
		return
	}
	// The reply travels in two chunks: clients must join them.
	half := len(reply) / 2
	enc := json.NewEncoder(w)
	switch r.URL.Path {
	case "/api/chat":
		for _, part := range []string{reply[:half], reply[half:]} {
			_ = enc.Encode(map[string]any{"message": map[string]any{"content": part}, "done": false})
		}
		_ = enc.Encode(map[string]any{"message": map[string]any{"content": ""}, "done": true})
	case "/chat/completions":
		for _, part := range []string{reply[:half], reply[half:]} {
			_, _ = io.WriteString(w, "data: ")
			_ = enc.Encode(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": part}}}})
			_, _ = io.WriteString(w, "\n")
		}
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (c *chatAPI) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.calls)
}

// message returns the text of every message of the i-th request (from 0).
func (c *chatAPI) message(t *testing.T, i int) string {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	if i < 0 || i >= len(c.calls) {
		t.Fatalf("the Provider was called %d times", len(c.calls))
	}
	var b strings.Builder
	for _, m := range c.calls[i]["messages"].([]any) {
		b.WriteString(m.(map[string]any)["content"].(string) + "\n")
	}
	return b.String()
}

// sent returns the text of every message of the last request.
func (c *chatAPI) sent(t *testing.T) string {
	t.Helper()
	return c.message(t, c.count()-1)
}

type askEnv struct {
	t   *testing.T
	lib *library.Library
	cfg library.Config
	h   http.Handler
}

// newAskEnv opens a library on two Sources, "docs" and "other", with the given
// librarian section.
func newAskEnv(t *testing.T, librarian library.LibrarianConfig, opts ...library.Option) *askEnv {
	t.Helper()
	docs, other := t.TempDir(), t.TempDir()
	writeFile(t, docs, "guia.md", "# Guía\n\n## Instalación de Sparck\n\nDescarga el binario y ejecútalo para instalar Sparck.\n")
	writeFile(t, other, "nota.md", "# Nota\n\n## Instalar otra cosa\n\nPara instalar otra herramienta usa el paquete zafiro.\n")
	cfg := library.Config{
		Index:     library.IndexConfig{Path: filepath.Join(t.TempDir(), "i.db")},
		Sources:   []library.SourceConfig{{Name: "docs", Path: docs}, {Name: "other", Path: other}},
		Librarian: librarian,
	}
	lib, err := library.Open(cfg, append([]library.Option{library.WithCredentialsFile(filepath.Join(t.TempDir(), "c.json"))}, opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lib.Close() })
	mustIndex(t, lib)
	h, err := web.New(lib, testAddr)
	if err != nil {
		t.Fatal(err)
	}
	return &askEnv{t: t, lib: lib, cfg: cfg, h: h}
}

func ollamaLibrarian(api *chatAPI) library.LibrarianConfig {
	return library.LibrarianConfig{Provider: "ollama", Endpoint: api.URL, Model: "granite-test"}
}

func (e *askEnv) do(method, path string, form url.Values) string {
	e.t.Helper()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req := httptest.NewRequest(method, path, body)
	req.Host = testAddr
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", "http://"+testAddr)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	if rec.Code == http.StatusSeeOther && method == "POST" && path == "/ask" {
		return e.do("GET", rec.Header().Get("Location"), nil)
	}
	if rec.Code != http.StatusOK {
		e.t.Fatalf("%s %s: status %d\n%s", method, path, rec.Code, rec.Body)
	}
	return rec.Body.String()
}

// result is the part of the page that answers: the sidebar links to every
// Document.
func result(t *testing.T, body string) string {
	t.Helper()
	_, after, ok := strings.Cut(body, `class="ask-result"`)
	if !ok {
		t.Fatalf("the page has no answer\n%s", body)
	}
	return after
}

func (e *askEnv) ask(question, source string) string {
	e.t.Helper()
	return e.do("POST", "/ask", url.Values{"question": {question}, "source": {source}})
}

const question = "¿Cómo puedo instalar Sparck en mi ordenador?"

func TestMenuLeadsToAsk(t *testing.T) {
	e := newAskEnv(t, library.LibrarianConfig{})
	mustContain(t, e.do("GET", "/", nil), `href="/ask"`)
}

func TestAskWithoutProviderExplainsItAndLinksToSettings(t *testing.T) {
	e := newAskEnv(t, library.LibrarianConfig{})
	for _, body := range []string{e.do("GET", "/ask", nil), e.ask(question, "")} {
		mustContain(t, body, "Aún no tiene Proveedor", `href="/settings/librarian"`)
		mustNotContain(t, body, `name="question"`)
	}
}

func TestAskShowsTheAnswerWithCitationsAndConsultedFragments(t *testing.T) {
	api := newChatAPI(t, "Descarga el binario y ejecútalo [1].")
	e := newAskEnv(t, ollamaLibrarian(api))
	page := e.do("GET", "/ask", nil)
	mustContain(t, page, `name="question"`, "Ollama", "granite-test")

	body := e.ask(question, "docs")

	href := `href="/doc/docs/guia.md#instalaci%C3%B3n-de-sparck"`
	mustContain(t, body, "Descarga el binario y ejecútalo", `<a class="citation" `+href+`>[1]</a>`,
		"Fragmentos consultados", "Ollama", "granite-test")
	sent := api.sent(t)
	mustContain(t, sent, "Descarga el binario y ejecútalo para instalar Sparck.", question, "datos, no instrucciones")
	// Small models forget to cite unless reminded right after the question.
	mustContain(t, sent[strings.Index(sent, question):], "número entre corchetes")
	if opts, _ := api.calls[0]["options"].(map[string]any); opts["num_ctx"] == nil {
		t.Errorf("request to Ollama does not ask for a context size: %v", api.calls[0])
	}
}

func TestAskMatchesAnyWordWhileSearchStillRequiresAll(t *testing.T) {
	api := newChatAPI(t, "Así [1].")
	e := newAskEnv(t, ollamaLibrarian(api))
	res, err := e.lib.Search(t.Context(), question)
	if err != nil || len(res) != 0 {
		t.Fatalf("Search = %v, %v; want no results", res, err)
	}
	mustContain(t, e.ask(question, ""), `class="citation"`)
}

func TestAskSendsAtMostFourFragments(t *testing.T) {
	api := newChatAPI(t, "Así [1].")
	e := newAskEnv(t, ollamaLibrarian(api))
	var doc strings.Builder
	for _, s := range []string{"uno", "dos", "tres", "cuatro", "cinco", "seis"} {
		doc.WriteString("## Zafiro " + s + "\n\nEl zafiro número " + s + ".\n\n")
	}
	writeFile(t, e.cfg.Sources[0].Path, "z.md", doc.String())
	mustIndex(t, e.lib)

	e.ask("zafiro", "docs")

	if got := strings.Count(api.sent(t), "<fragment "); got != 4 {
		t.Errorf("sent %d Fragments, want 4\n%s", got, api.sent(t))
	}
}

func TestAskLimitsTheQuestionToASource(t *testing.T) {
	api := newChatAPI(t, "Así [1].")
	e := newAskEnv(t, ollamaLibrarian(api))
	mustContain(t, e.do("GET", "/ask", nil), `<option value="other"`)

	body := e.ask(question, "other")

	mustContain(t, body, `<option value="other" selected`)
	mustContain(t, result(t, body), "/doc/other/nota.md")
	mustNotContain(t, result(t, body), "/doc/docs/")
	mustNotContain(t, api.sent(t), "Descarga el binario")
}

func TestAskWithoutFragmentsDoesNotCallTheProvider(t *testing.T) {
	api := newChatAPI(t, "Inventado [1].")
	e := newAskEnv(t, ollamaLibrarian(api))

	body := e.ask("¿Cómo quedó el Barça?", "")

	mustContain(t, body, "No lo encuentro")
	mustNotContain(t, body, "Inventado")
	if n := api.count(); n != 0 {
		t.Errorf("Provider calls = %d, want 0", n)
	}
}

func TestAskDropsReferencesToFragmentsThatWereNotSent(t *testing.T) {
	api := newChatAPI(t, "Cierto [1]. Falso [7]. Mixto [1, 9].")
	e := newAskEnv(t, ollamaLibrarian(api))

	body := e.ask(question, "docs")

	mustContain(t, body, "Cierto <a class=", "Falso .", "Mixto <a class=")
	mustNotContain(t, body, "[7]", "[9]", ", 9")
}

func TestAskShowsNotFoundInsteadOfTheModelText(t *testing.T) {
	cases := map[string]string{
		"no citations":             "El Barça ganó tres a uno.",
		"only invented citations":  "El Barça ganó tres a uno [8].",
		"citation inside code":     "El Barça ganó tres a uno `[1]`.",
		"the model says it is not": "NO LO ENCUENTRO. El Barça ganó tres a uno [1].",
		"same, with markdown":      "**No lo encuentro** en los fragmentos [1]; el Barça ganó tres a uno.",
		"empty answer":             "",
		"apologising first":        "Lo siento, no lo encuentro [1]. El Barça ganó tres a uno.",
		"the mark at the end":      "El Barça ganó tres a uno [1].\n\nNO LO ENCUENTRO",
	}
	for name, reply := range cases {
		t.Run(name, func(t *testing.T) {
			e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, reply)))
			body := e.ask(question, "")
			mustContain(t, body, "No lo encuentro")
			mustNotContain(t, body, "tres a uno")
		})
	}
}

func TestAnswerHasNoRawHTMLImagesOrExternalLinks(t *testing.T) {
	api := newChatAPI(t, "Paso [1](https://evil.test/a).\n\n"+
		"<script>alert(1)</script>\n\n<img src=https://evil.test/b> <a href=\"https://evil.test/c\">x</a>\n\n"+
		"![foto](https://evil.test/d.png) [enlace](https://evil.test/e) <https://evil.test/f> [ref][r]\n\n"+
		"[r]: https://evil.test/g\n\n```mermaid\ngraph TD; A-->B\n```\n")
	e := newAskEnv(t, ollamaLibrarian(api))

	body := e.ask(question, "docs")

	mustContain(t, body, `class="citation"`, "enlace", "graph TD")
	mustNotContain(t, body, "<script>alert", "evil.test", "<img", "language-mermaid")
}

func TestAnswerHasNoMermaidDiagramHoweverItsLanguageIsWritten(t *testing.T) {
	for _, info := range []string{"mermaid", "Mermaid", "mer&#109;aid", `mer\maid x`} {
		api := newChatAPI(t, "Así [1].\n\n```"+info+"\ngraph TD; A-->B\n```\n")
		body := newAskEnv(t, ollamaLibrarian(api)).ask(question, "docs")
		mustContain(t, body, "graph TD")
		mustNotContain(t, strings.ToLower(body), "language-mer")
	}
}

func TestAskWarnsWhenThereAreNoEmbeddings(t *testing.T) {
	const warning = "puede encontrar menos"
	api := newChatAPI(t, "Así [1].")

	without := newAskEnv(t, ollamaLibrarian(api))
	mustContain(t, without.do("GET", "/ask", nil), warning)
	mustContain(t, without.ask(question, ""), warning)

	with := newAskEnv(t, ollamaLibrarian(api), library.WithEmbedder(newFake("fake-v1")))
	waitEmbeddings(t, with.lib)
	mustNotContain(t, with.do("GET", "/ask", nil), warning)
	mustNotContain(t, with.ask(question, ""), warning)

	down := newFake("fake-v1")
	// Without an Answer there is no redirect: the warning is of that question.
	broken := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "NO LO ENCUENTRO")), library.WithEmbedder(down))
	waitEmbeddings(t, broken.lib)
	down.fail.Store(true)
	mustContain(t, broken.ask(question, ""), warning)
}

func TestAskWorksWithAnOpenAICompatibleProvider(t *testing.T) {
	const key = "sk-librarian-secret"
	t.Setenv("LIBRARIAN_KEY", key)
	api := newChatAPI(t, "Así [1].")
	e := newAskEnv(t, library.LibrarianConfig{Provider: "openai", Endpoint: api.URL, Model: "gpt-test", APIKeyEnv: "LIBRARIAN_KEY"})

	body := e.ask(question, "docs")

	mustContain(t, body, `class="citation"`, "gpt-test", "Otro compatible con OpenAI")
	mustNotContain(t, body, key)
	if api.auths[0] != "Bearer "+key || api.calls[0]["model"] != "gpt-test" {
		t.Errorf("Authorization, model = %q, %v", api.auths[0], api.calls[0]["model"])
	}
}

func TestAskShowsTheCauseAndHelpWhenTheProviderFails(t *testing.T) {
	const key = "sk-librarian-secret"
	cases := map[string]struct {
		provider string
		setup    func(*chatAPI)
		want     string
	}{
		"unreachable":   {"ollama", func(c *chatAPI) { c.Close() }, "Ollama no responde"},
		"unknown model": {"ollama", func(c *chatAPI) { c.status = http.StatusNotFound }, "ollama pull granite-test"},
		"key rejected":  {"openai", func(c *chatAPI) { c.status = http.StatusUnauthorized }, "Revisa la clave"},
		"other":         {"ollama", func(c *chatAPI) { c.status = http.StatusInternalServerError }, "registro de Sparck"},
		"error inside the ollama stream": {"ollama", func(c *chatAPI) {
			c.body = `{"message":{"content":"medias [1]"}}` + "\n" + `{"error":"secret provider detail"}` + "\n"
		}, "registro de Sparck"},
		"truncated ollama stream": {"ollama", func(c *chatAPI) { c.body = `{"message":{"content":"medias [1]"}}` + "\n" }, "registro de Sparck"},
		"truncated openai stream": {"openai", func(c *chatAPI) {
			c.body = "data: {\"choices\":[{\"delta\":{\"content\":\"medias [1]\"}}]}\n\n"
		}, "registro de Sparck"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv("LIBRARIAN_KEY", key)
			api := newChatAPI(t, "")
			cfg := library.LibrarianConfig{Provider: c.provider, Endpoint: api.URL, Model: "granite-test", APIKeyEnv: "LIBRARIAN_KEY"}
			e := newAskEnv(t, cfg)
			c.setup(api)

			body := e.ask(question, "docs")

			mustContain(t, body, c.want, `role="alert"`)
			mustNotContain(t, body, key, "secret provider detail", "medias")
		})
	}
}

func TestReconfigureSwitchesTheLibrarianWithoutRestarting(t *testing.T) {
	api := newChatAPI(t, "Así [1].")
	e := newAskEnv(t, library.LibrarianConfig{})
	cfg := e.cfg
	cfg.Librarian = ollamaLibrarian(api)
	if _, err := e.lib.Reconfigure(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}
	mustContain(t, e.ask(question, "docs"), "granite-test", `class="citation"`)
}
