package tests

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/dduyn/sparck/internal/library"
)

// gatedChat is a fake generation Provider (Ollama and OpenAI) that writes one
// part each time the test sends it: the test controls when the model "writes".
type gatedChat struct {
	*httptest.Server
	parts     chan string   // closed: the reply is complete
	cancelled chan struct{} // closed when Sparck gives up on the request
}

// breakReply, sent as a part, makes the Provider fail half way.
const breakReply = "!break"

func newGatedChat(t *testing.T) *gatedChat {
	t.Helper()
	g := &gatedChat{parts: make(chan string), cancelled: make(chan struct{})}
	g.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		ollama := r.URL.Path == "/api/chat"
		enc := json.NewEncoder(w)
		w.(http.Flusher).Flush()
		for {
			select {
			case <-r.Context().Done():
				close(g.cancelled)
				return
			case part, more := <-g.parts:
				switch {
				case part == breakReply:
					_, _ = io.WriteString(w, `data: {"error":"secret provider detail"}`+"\n"+`{"error":"secret provider detail"}`+"\n")
					return
				case !more && ollama:
					_ = enc.Encode(map[string]any{"done": true})
					return
				case !more:
					_, _ = io.WriteString(w, "data: [DONE]\n\n")
					return
				case ollama:
					_ = enc.Encode(map[string]any{"message": map[string]any{"content": part}})
				default:
					_, _ = io.WriteString(w, "data: ")
					_ = enc.Encode(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": part}}}})
				}
				w.(http.Flusher).Flush()
			}
		}
	}))
	t.Cleanup(g.Close)
	return g
}

func (g *gatedChat) write(t *testing.T, part string) {
	t.Helper()
	select {
	case g.parts <- part:
	case <-time.After(5 * time.Second):
		t.Fatalf("Sparck is not reading the reply (part %q)", part)
	}
}

// update is one line of the stream the page reads while the Answer is written.
type update struct {
	Result       string `json:"result"` // inner HTML of the answer section
	Notice       string `json:"notice"` // warnings about the search
	Done         bool   `json:"done"`
	Conversation int64  `json:"conversation"`
}

type askStream struct {
	t      *testing.T
	lines  *bufio.Scanner
	cancel context.CancelFunc
}

// stream asks as the page's script does, over a real connection.
func (e *askEnv) stream(question string) *askStream {
	e.t.Helper()
	srv := httptest.NewServer(e.h)
	e.t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	e.t.Cleanup(cancel)
	form := url.Values{"question": {question}, "source": {"docs"}}
	req, err := http.NewRequestWithContext(ctx, "POST", srv.URL+"/ask", strings.NewReader(form.Encode()))
	if err != nil {
		e.t.Fatal(err)
	}
	req.Host = testAddr
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "http://"+testAddr)
	req.Header.Set("Accept", "application/x-ndjson")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { resp.Body.Close() })
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "application/x-ndjson" {
		e.t.Fatalf("status %d, Content-Type %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	lines := bufio.NewScanner(resp.Body)
	lines.Buffer(nil, 1<<20)
	return &askStream{t: e.t, lines: lines, cancel: cancel}
}

func (s *askStream) next() update {
	s.t.Helper()
	if !s.lines.Scan() {
		s.t.Fatalf("the stream ended: %v", s.lines.Err())
	}
	var u update
	if err := json.Unmarshal(s.lines.Bytes(), &u); err != nil {
		s.t.Fatalf("update %q: %v", s.lines.Text(), err)
	}
	return u
}

// rest reads up to the last update, which it returns after all the results seen.
func (s *askStream) rest() (last update, seen string) {
	s.t.Helper()
	for !last.Done {
		last = s.next()
		seen += last.Result
	}
	return last, seen
}

func gatedEnv(t *testing.T, adapter string) (*askEnv, *gatedChat) {
	t.Helper()
	api := newGatedChat(t)
	return newAskEnv(t, library.LibrarianConfig{Provider: adapter, Endpoint: api.URL, Model: "granite-test"}), api
}

func TestTheAnswerArrivesBeforeTheProviderFinishes(t *testing.T) {
	for _, adapter := range []string{"ollama", "openai"} {
		t.Run(adapter, func(t *testing.T) {
			e, api := gatedEnv(t, adapter)
			s := e.stream(question)

			mustContain(t, s.next().Result, question)
			api.write(t, "Descarga el binario [1]. ")
			u := s.next()
			mustContain(t, u.Result, "Descarga el binario", `class="citation"`)
			if u.Done {
				t.Error("done before the Provider finished")
			}
			api.write(t, "Y ejecútalo.")
			mustContain(t, s.next().Result, "Y ejecútalo.")
			close(api.parts)
			last, _ := s.rest()
			mustContain(t, last.Result, "Y ejecútalo.")
		})
	}
}

func TestNoModelTextIsSentBeforeTheFirstCitation(t *testing.T) {
	cases := map[string][]string{
		"no citations":                 {"El Barça ganó ", "tres a uno."},
		"invented citation":            {"El Barça ganó tres a uno [8]."},
		"inside code still being open": {"El Barça ganó tres a uno `[1]", "` hoy."},
		"says it is not there":         {"NO LO ENCUENTRO. El Barça ganó tres a uno [1]."},
	}
	for name, parts := range cases {
		t.Run(name, func(t *testing.T) {
			e, api := gatedEnv(t, "ollama")
			s := e.stream(question)
			go func() {
				for _, p := range parts {
					api.parts <- p
				}
				close(api.parts)
			}()

			last, seen := s.rest()

			mustContain(t, last.Result, "No lo encuentro")
			mustNotContain(t, seen, "tres a uno")
		})
	}
}

func TestTheStreamedAnswerEndsLikeTheOneWithoutJavaScript(t *testing.T) {
	const reply = "Descarga el binario [1]. Falso [7].\n\n![foto](https://evil.test/d.png)"
	e, api := gatedEnv(t, "ollama")
	s := e.stream(question)
	api.write(t, reply)
	close(api.parts)
	last, seen := s.rest()
	mustNotContain(t, seen, "evil.test", "[7]")

	e2 := newAskEnv(t, ollamaLibrarian(newChatAPI(t, reply)))
	page := e2.ask(question, "docs")

	mustContain(t, page, last.Result)
	mustContain(t, last.Notice, "puede encontrar menos")
	mustContain(t, page, last.Notice)
}

func TestAFailureHalfWayKeepsWhatWasWrittenAndShowsTheCause(t *testing.T) {
	for _, adapter := range []string{"ollama", "openai"} {
		t.Run(adapter, func(t *testing.T) {
			e, api := gatedEnv(t, adapter)
			s := e.stream(question)
			api.write(t, "Descarga el binario [1].")
			api.write(t, breakReply)

			last, seen := s.rest()

			mustContain(t, last.Result, "Descarga el binario", `role="alert"`, "registro de Sparck")
			mustNotContain(t, last.Result, "No lo encuentro")
			mustNotContain(t, seen, "secret provider detail")
		})
	}
}

func TestLeavingCancelsTheRequestToTheProvider(t *testing.T) {
	for _, adapter := range []string{"ollama", "openai"} {
		t.Run(adapter, func(t *testing.T) {
			e, api := gatedEnv(t, adapter)
			s := e.stream(question)
			api.write(t, "Descarga el binario [1].")

			s.cancel()

			select {
			case <-api.cancelled:
			case <-time.After(5 * time.Second):
				t.Fatal("the request to the Provider was not cancelled")
			}
		})
	}
}

func TestTheStreamIsProtectedFromOtherSites(t *testing.T) {
	api := newChatAPI(t, "Así [1].")
	e := newAskEnv(t, ollamaLibrarian(api))
	req := httptest.NewRequest("POST", "/ask", strings.NewReader("question=Sparck"))
	req.Host = testAddr
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/x-ndjson")
	req.Header.Set("Origin", "http://evil.test")
	rec := httptest.NewRecorder()

	e.h.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden || api.count() != 0 {
		t.Errorf("status %d, Provider calls %d; want 403 and none", rec.Code, api.count())
	}
}

func TestAskPageCarriesWhatTheScriptNeeds(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))

	page := e.do("GET", "/ask", nil)

	// htmx must not post the form: ask.js reads the reply as it arrives.
	mustContain(t, page, `<script src="/static/ask.js" defer></script>`, `hx-boost="false"`,
		`class="ask-stop" hidden`, `class="ask-status" role="status"`, `class="ask-output"`)
	mustContain(t, e.do("GET", "/static/ask.js", nil), "application/x-ndjson")
}

// Shift+Enter still breaks the line, and an Enter that ends a composition (accents,
// other scripts) is not meant for the form. The keys themselves are checked by hand.
func TestEnterSendsTheQuestionOnThePageAndInThePanel(t *testing.T) {
	e := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Así [1].")))

	for _, path := range []string{"/ask", "/ask/panel"} {
		mustContain(t, e.do("GET", path, nil), `enterkeyhint="send"`)
	}
	mustContain(t, e.do("GET", "/static/ask.js", nil), `"Enter"`, "shiftKey", "isComposing", "requestSubmit")
}

// Each reply looks cited half way, and turns out not to be once it is complete.
func TestAReferenceThatMayStillStopBeingACitationSendsNothing(t *testing.T) {
	cases := map[string][]string{
		"double backticks":      {"Gana ``a [1]. ", "`` hoy."},
		"an HTML comment":       {"Gana <!-- [1]. ", " --> hoy."},
		"an HTML attribute":     {"Gana <a title=\"[1]. ", "\">x</a> hoy."},
		"an image":              {"Gana ![[1]. ", "](http://x/a.png) hoy."},
		"a link destination":    {"Gana [x](http://a/[1].", ") hoy."},
		"the mark still coming": {"Gana según [1], no lo", " encuentro."},
	}
	for name, parts := range cases {
		t.Run(name, func(t *testing.T) {
			e, api := gatedEnv(t, "ollama")
			s := e.stream(question)
			go func() {
				for _, p := range parts {
					api.parts <- p
				}
				close(api.parts)
			}()

			last, seen := s.rest()

			mustContain(t, last.Result, "No lo encuentro")
			mustNotContain(t, seen, "Gana")
		})
	}
}

func TestTextRejectedByALaterMarkIsNotKept(t *testing.T) {
	e, api := gatedEnv(t, "ollama")
	s := e.stream(question)
	s.next()
	api.write(t, "Gana el Barça [1]. ")
	mustContain(t, s.next().Result, "Gana")
	api.write(t, "NO LO ENCUENTRO")
	mustNotContain(t, s.next().Result, "Gana")
	api.write(t, breakReply)

	last, _ := s.rest()

	mustContain(t, last.Result, `role="alert"`)
	mustNotContain(t, last.Result, "Gana")
}

func TestAReaderThatFallsBehindIsNotTheProviderGoingSilent(t *testing.T) {
	api := slowChat(t, 20*time.Millisecond, "Descarga el binario [1]. ", "Y ya.")
	e := newAskEnv(t, library.LibrarianConfig{Provider: "ollama", Endpoint: api.URL, Model: "m"}, library.WithAnswerSilence(100*time.Millisecond))

	a, err := e.lib.Ask(t.Context(), question, library.Conversation{}, func(library.Answer) { time.Sleep(300 * time.Millisecond) })

	if err != nil || a.Cause != "" || a.HTML == "" {
		t.Errorf("Cause %q, HTML %q, err %v; want the whole Answer", a.Cause, a.HTML, err)
	}
}
