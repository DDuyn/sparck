package web

import (
	"html/template"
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
	a, err := s.lib.Ask(r.Context(), v.Question, filters...)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	v.Asked, v.TextOnly = true, a.TextOnly
	// a.HTML sale de render.Answer, que no deja HTML, imágenes ni enlaces del modelo.
	v.Answer = template.HTML(a.HTML)
	if a.Cause != "" {
		info := s.lib.Librarian()
		v.Problem = failureText(a.Cause, providerByID(info.Provider), info.Model)
	}
	for i, p := range a.Passages {
		v.Fragments = append(v.Fragments, fragmentView{
			Number: i + 1, Title: p.Title, Breadcrumb: p.Breadcrumb, Source: p.Source, Path: p.Path,
			Href: library.CitationHref(p),
		})
	}
	s.renderAsk(w, r, v)
}

func (s *server) renderAsk(w http.ResponseWriter, r *http.Request, v *askView) {
	data := &pageData{Ask: v}
	s.withTree(r, data, "", "")
	s.render(w, r, http.StatusOK, "ask", data)
}

// providerByID es la entrada del catálogo con ese id.
func providerByID(id string) library.Provider {
	for _, p := range library.Providers() {
		if p.ID == id {
			return p
		}
	}
	return library.Provider{ID: id}
}
