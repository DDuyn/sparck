package web

import (
	"bytes"
	"encoding/json"
	"html/template"
	"log"
	"net/http"
	"strings"

	"github.com/dduyn/sparck/internal/library"
)

// askView son los datos de /ask.
type askView struct {
	Provider string // nombre del Proveedor; vacío: no hay ninguno
	Model    string
	Sources  []string
	Source   string // Fuente a la que se limita la pregunta
	Question string
	TextOnly bool // sin búsqueda por significado

	Asked     bool
	Answer    template.HTML // vacío con Asked y sin Problem: no lo encuentra
	Fragments []fragmentView
	Problem   string // el Proveedor falló: causa y ayuda
	Writing   bool   // la Respuesta aún no ha terminado
}

// fragmentView es un Fragmento consultado.
type fragmentView struct {
	Number                                int
	Title, Breadcrumb, Source, Path, Href string
}

func (s *server) askView(source string) *askView {
	v := &askView{Source: source}
	if info := s.lib.Librarian(); info.Provider != "none" {
		v.Provider, v.Model = presentationOf(library.Provider{ID: info.Provider}).Name, info.Model
	}
	for _, src := range s.lib.Config().Sources {
		v.Sources = append(v.Sources, src.Name)
	}
	return v
}

func (s *server) askPage(w http.ResponseWriter, r *http.Request) {
	v := s.askView(r.URL.Query().Get("source"))
	st, err := s.lib.Status(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	v.TextOnly = !st.Embeddings.Enabled || st.Embeddings.Embedded == 0
	s.renderAsk(w, r, v)
}

// streamType pide la Respuesta mientras se escribe: un askUpdate por línea.
const streamType = "application/x-ndjson"

// askUpdate es el estado de la respuesta en un momento dado. Sus trozos de HTML
// son los mismos que pinta la página sin JavaScript.
type askUpdate struct {
	Result string `json:"result"` // interior de la sección de la respuesta
	Notice string `json:"notice"` // avisos sobre la búsqueda
	Done   bool   `json:"done"`
}

func (s *server) ask(w http.ResponseWriter, r *http.Request) {
	v := s.askView(r.PostFormValue("source"))
	v.Question = strings.TrimSpace(r.PostFormValue("question"))
	if v.Provider == "" || v.Question == "" {
		s.renderAsk(w, r, v)
		return
	}
	var filters []library.Filter
	if v.Source != "" {
		filters = append(filters, library.Source(v.Source))
	}
	stream := r.Header.Get("Accept") == streamType
	var progress library.Progress
	var written string // lo que ya se ha enviado de la Respuesta
	if stream {
		progress = func(a library.Answer) {
			written = a.HTML
			s.fill(v, a)
			v.Writing = true
			s.sendUpdate(w, r, v)
		}
	}
	a, err := s.lib.Ask(r.Context(), v.Question, progress, filters...)
	if r.Context().Err() != nil {
		return // quien preguntaba ha parado o se ha ido
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	// Un fallo a media Respuesta conserva lo escrito.
	if a.Cause != "" {
		a.HTML = written
	}
	s.fill(v, a)
	if stream {
		v.Writing = false
		s.sendUpdate(w, r, v)
		return
	}
	s.renderAsk(w, r, v)
}

// fill pone en v lo que el Bibliotecario ha contestado.
func (s *server) fill(v *askView, a library.Answer) {
	v.Asked, v.TextOnly = true, a.TextOnly
	// a.HTML sale de render.Answer, que no deja HTML, imágenes ni enlaces del modelo.
	v.Answer = template.HTML(a.HTML)
	if a.Cause != "" {
		info := s.lib.Librarian()
		p, _ := library.Lookup(info.Provider)
		v.Problem = failureText(a.Cause, p, info.Model)
	}
	v.Fragments = nil
	for i, p := range a.Passages {
		v.Fragments = append(v.Fragments, fragmentView{
			Number: i + 1, Title: p.Title, Breadcrumb: p.Breadcrumb, Source: p.Source, Path: p.Path,
			Href: library.CitationHref(p),
		})
	}
}

// sendUpdate envía el estado de v como una línea y no la deja en el búfer.
func (s *server) sendUpdate(w http.ResponseWriter, r *http.Request, v *askView) {
	u := askUpdate{Done: !v.Writing}
	for name, out := range map[string]*string{"result": &u.Result, "notice": &u.Notice} {
		var buf bytes.Buffer
		if err := s.pages["ask"].ExecuteTemplate(&buf, name, &pageData{Ask: v}); err != nil {
			log.Printf("web: template %s: %v", name, err)
			return // el flujo acaba sin Done: la página lo da por fallido
		}
		*out = buf.String()
	}
	w.Header().Set("Content-Type", streamType)
	w.Header().Set("Vary", "Accept")
	// Un fallo al escribir es que se han ido: el contexto de la petición lo dice.
	_ = json.NewEncoder(w).Encode(u)
	_ = http.NewResponseController(w).Flush()
}

func (s *server) renderAsk(w http.ResponseWriter, r *http.Request, v *askView) {
	data := &pageData{Ask: v}
	s.withTree(r, data, "", "")
	s.render(w, r, http.StatusOK, "ask", data)
}
