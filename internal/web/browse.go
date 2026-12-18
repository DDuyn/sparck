package web

import (
	"net/http"
	"time"

	"github.com/dduyn/sparck/internal/library"
)

// docLink es un Documento listo para enlazar.
type docLink struct {
	Title  string
	Type   string
	Source string
	Path   string
	Href   string // ruta de la app del Documento
}

func newDocLink(r library.DocRef) docLink {
	return docLink{Title: r.Title, Type: r.Type, Source: r.Source, Path: r.Path, Href: library.DocRoute(r.Source, r.Path)}
}

func docLinks(refs []library.DocRef) []docLink {
	out := make([]docLink, len(refs))
	for i, r := range refs {
		out[i] = newDocLink(r)
	}
	return out
}

// recentView es un Documento reciente con la fecha de su archivo.
type recentView struct {
	docLink
	ModTime time.Time
}

// specView es una spec con sus artefactos listos para enlazar.
type specView struct {
	Source, ID, Slug, Title string
	Docs                    []docLink
}

func (s *server) home(w http.ResponseWriter, r *http.Request) {
	ov, err := s.lib.Overview(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if len(ov.Sources) == 0 {
		http.Redirect(w, r, "/welcome", http.StatusSeeOther)
		return
	}
	data := &pageData{Summaries: ov.Sources, Empty: true}
	for _, src := range ov.Sources {
		if src.Docs > 0 {
			data.Empty = false
		}
	}
	for _, rec := range ov.Recent {
		data.Recent = append(data.Recent, recentView{docLink: newDocLink(rec.DocRef), ModTime: rec.ModTime})
	}
	s.withTree(r, data, "", "")
	s.render(w, r, http.StatusOK, "home", data)
}

func (s *server) specs(w http.ResponseWriter, r *http.Request) {
	groups, err := s.lib.Specs(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	data := &pageData{}
	for _, g := range groups {
		data.Specs = append(data.Specs, specView{Source: g.Source, ID: g.ID, Slug: g.Slug, Title: g.Title, Docs: docLinks(g.Docs)})
	}
	s.withTree(r, data, "", "")
	s.render(w, r, http.StatusOK, "specs", data)
}
