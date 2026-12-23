package tests

import (
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/dduyn/sparck/internal/library"
)

const (
	gone          = "ya no está en la biblioteca"
	citedAnchor   = "#instalaci%C3%B3n-de-sparck"
	citedFragment = `<li value="1">`
)

// savedCitation asks once and returns the address of the conversation and the
// Document it cites.
func savedCitation(t *testing.T) (e *askEnv, path, doc string) {
	t.Helper()
	e = newAskEnv(t, ollamaLibrarian(newChatAPI(t, "Descarga el binario [1].")))
	path = conversationPath(e.askIn(0, question).SavedIn)
	return e, path, filepath.Join(e.cfg.Sources[0].Path, "guia.md")
}

func (e *askEnv) reindex() {
	e.t.Helper()
	mustIndex(e.t, e.lib)
}

// consulted returns the first consulted Fragment of the page.
func consulted(t *testing.T, page string) string {
	t.Helper()
	m := regexp.MustCompile(citedFragment + `.*</li>`).FindString(page)
	if m == "" {
		t.Fatalf("the page has no consulted Fragment\n%s", page)
	}
	return m
}

func mustBeGone(t *testing.T, page string) {
	t.Helper()
	answer := result(t, page)
	mustContain(t, answer, "Descarga el binario", `<span class="citation">[1]</span>`)
	if f := consulted(t, answer); !strings.Contains(f, gone) || !strings.Contains(f, "Guía") || strings.Contains(f, "<a ") {
		t.Errorf("consulted Fragment = %s, want the saved title, no link and %q", f, gone)
	}
	if strings.Contains(answer, `href="/doc/docs/guia.md`) {
		t.Error("the Answer still links to the Document that is gone")
	}
}

func mustBeLinked(t *testing.T, page string) {
	t.Helper()
	answer := result(t, page)
	mustContain(t, answer, `<a class="citation" href="/doc/docs/guia.md`+citedAnchor+`">[1]</a>`)
	if f := consulted(t, answer); strings.Contains(f, gone) || !strings.Contains(f, `<a href="/doc/docs/guia.md`+citedAnchor+`">Guía</a>`) {
		t.Errorf("consulted Fragment = %s, want a link", f)
	}
}

func TestASavedCitationOfADocumentThatIsGoneHasNoLink(t *testing.T) {
	cases := map[string]func(t *testing.T, e *askEnv, doc string){
		"deleted": func(t *testing.T, _ *askEnv, doc string) {
			if err := os.Remove(doc); err != nil {
				t.Fatal(err)
			}
		},
		"renamed": func(t *testing.T, _ *askEnv, doc string) {
			if err := os.Rename(doc, filepath.Join(filepath.Dir(doc), "manual.md")); err != nil {
				t.Fatal(err)
			}
		},
		"moved": func(t *testing.T, _ *askEnv, doc string) {
			sub := filepath.Join(filepath.Dir(doc), "sub")
			if err := os.Mkdir(sub, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(doc, filepath.Join(sub, "guia.md")); err != nil {
				t.Fatal(err)
			}
		},
		"Source removed": func(t *testing.T, e *askEnv, _ string) {
			cfg := e.cfg
			cfg.Sources = cfg.Sources[1:]
			if _, err := e.lib.Reconfigure(t.Context(), cfg); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, remove := range cases {
		t.Run(name, func(t *testing.T) {
			e, path, doc := savedCitation(t)
			remove(t, e, doc)
			e.reindex()

			_, page := e.get(path)

			mustBeGone(t, page)
		})
	}
}

func TestTheAnswerIsStillShownWhenEveryDocumentItCitesIsGone(t *testing.T) {
	api := newChatAPI(t, "Descarga el binario [1][2].")
	e := newAskEnv(t, ollamaLibrarian(api))
	a, err := e.lib.Ask(t.Context(), question, library.Conversation{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Passages) != 2 {
		t.Fatalf("cited %+v, want a Fragment of each Source", a.Passages)
	}
	for i, name := range []string{"guia.md", "nota.md"} {
		if err := os.Remove(filepath.Join(e.cfg.Sources[i].Path, name)); err != nil {
			t.Fatal(err)
		}
	}
	e.reindex()

	_, page := e.get(conversationPath(a.SavedIn))

	answer := result(t, page)
	mustContain(t, answer, "Descarga el binario", `<span class="citation">[1]</span>`, `<span class="citation">[2]</span>`)
	if got := strings.Count(answer, gone); got != 2 {
		t.Errorf("%d consulted Fragments say they are gone, want 2\n%s", got, answer)
	}
}

func TestASavedCitationOfAChangedDocumentLinksToItsCurrentVersion(t *testing.T) {
	e, path, doc := savedCitation(t)
	writeFile(t, filepath.Dir(doc), filepath.Base(doc), "# Manual nuevo\n\nSin aquella sección.\n")
	e.reindex()

	_, page := e.get(path)

	// El enlace lleva el título que tenía al contestar.
	mustBeLinked(t, page)
}

func TestASavedCitationLinksAgainWhenItsDocumentComesBack(t *testing.T) {
	e, path, doc := savedCitation(t)
	content, err := os.ReadFile(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(doc); err != nil {
		t.Fatal(err)
	}
	e.reindex()
	_, page := e.get(path)
	mustBeGone(t, page)

	writeFile(t, filepath.Dir(doc), filepath.Base(doc), string(content))
	e.reindex()

	_, page = e.get(path)
	mustBeLinked(t, page)
}

func TestAnEarlierCitationStaysUnlinkedWhenTheConversationIsPaintedAgain(t *testing.T) {
	e, path, doc := savedCitation(t)
	_, page := e.get(path)
	carried := turns(page)
	if err := os.Remove(doc); err != nil {
		t.Fatal(err)
	}
	e.reindex()

	// Con la pregunta vacía, la Conversación vuelve a pintarse con lo que trae el navegador.
	page = e.do("POST", "/ask", url.Values{"turn": carried})

	mustBeGone(t, page)
}
