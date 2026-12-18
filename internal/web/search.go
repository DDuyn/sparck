package web

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/DDuyn-ENC/library/internal/library"
)

// maxResults es el nº máximo de resultados que se pintan: una búsqueda muy
// amplia no debe devolver cientos de KB de HTML mientras se escribe.
const maxResults = 50

// searchQuery es la consulta de búsqueda tal como viene en la URL.
type searchQuery struct {
	Q, Source, Type, Spec string
}

func parseSearchQuery(r *http.Request) searchQuery {
	v := r.URL.Query()
	trim := func(k string) string { return strings.TrimSpace(v.Get(k)) }
	return searchQuery{Q: trim("q"), Source: trim("source"), Type: trim("type"), Spec: trim("spec")}
}

// HasFilters indica si hay algún filtro activo.
func (q searchQuery) HasFilters() bool { return q.Source != "" || q.Type != "" || q.Spec != "" }

func (q searchQuery) filters() []library.Filter {
	var fs []library.Filter
	if q.Source != "" {
		fs = append(fs, library.Source(q.Source))
	}
	if q.Type != "" {
		fs = append(fs, library.OfType(q.Type))
	}
	if q.Spec != "" {
		fs = append(fs, library.Spec(q.Spec))
	}
	return fs
}

// URL es la dirección canónica de la búsqueda: sin parámetros vacíos.
func (q searchQuery) URL() string {
	v := url.Values{}
	set := func(k, val string) {
		if val != "" {
			v.Set(k, val)
		}
	}
	set("q", q.Q)
	set("source", q.Source)
	set("type", q.Type)
	set("spec", q.Spec)
	if len(v) == 0 {
		return "/search"
	}
	return "/search?" + v.Encode()
}

// resultView es un resultado de búsqueda listo para pintar.
type resultView struct {
	Title      string
	Type       string
	Source     string
	Path       string
	SpecID     string
	Breadcrumb string
	Href       string // el documento, con el ancla de la sección que coincide
	Snippet    []library.Span
}

func (s *server) search(w http.ResponseWriter, r *http.Request) {
	q := parseSearchQuery(r)
	data := &pageData{Query: q}
	if q.Q != "" {
		hits, err := s.lib.Search(r.Context(), q.Q, q.filters()...)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		data.Total = len(hits)
		if len(hits) > maxResults {
			hits = hits[:maxResults]
		}
		for _, h := range hits {
			data.Results = append(data.Results, resultView{
				Title:      h.Title,
				Type:       h.Type,
				Source:     h.Source,
				Path:       h.Path,
				SpecID:     h.SpecID,
				Breadcrumb: h.Breadcrumb,
				Href:       library.DocRoute(h.Source, h.Path) + (&url.URL{Fragment: h.Anchor}).String(),
				Snippet:    h.Snippet,
			})
		}
	}
	s.withTree(r, data, "", "")
	if isPartial(r) {
		// La URL de cada búsqueda la fija el servidor: la primera desde otra
		// página añade una entrada al historial y las siguientes la reemplazan,
		// para que el botón atrás no recorra cada tecla pulsada.
		if cur, err := url.Parse(r.Header.Get("HX-Current-URL")); err == nil && cur.Path == "/search" {
			w.Header().Set("HX-Replace-Url", q.URL())
		} else {
			w.Header().Set("HX-Push-Url", q.URL())
		}
	}
	s.render(w, r, http.StatusOK, "search", data)
}
