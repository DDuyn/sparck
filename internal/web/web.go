// Package web sirve la biblioteca por HTTP: páginas HTML con plantillas
// (layout + parciales) y navegación con htmx. Cada ruta devuelve la página
// completa, o solo el fragmento que cambia si la petición viene de htmx, de modo
// que todas las URLs son navegables y enlazables.
package web

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/DDuyn-ENC/library"
)

//go:embed templates static
var assets embed.FS

// Library es lo que la web necesita de la biblioteca.
type Library interface {
	Tree(ctx context.Context) ([]*library.TreeNode, error)
	Doc(ctx context.Context, source, relPath string) (library.Document, error)
	Search(ctx context.Context, query string, filters ...library.Filter) ([]library.Result, error)
}

func init() {
	// Los tipos de las extensiones comunes no deben depender del registro de
	// Windows, que a veces sirve .js como text/plain.
	_ = mime.AddExtensionType(".js", "text/javascript; charset=utf-8")
	_ = mime.AddExtensionType(".css", "text/css; charset=utf-8")
}

type server struct {
	lib   Library
	pages map[string]*template.Template // por página: layout + parciales + la página
}

// New construye el manejador HTTP de la web sobre lib.
func New(lib Library) (http.Handler, error) {
	s := &server{lib: lib, pages: map[string]*template.Template{}}
	for _, page := range []string{"doc", "home", "search", "notfound", "error"} {
		t, err := template.ParseFS(assets, "templates/layout.html", "templates/tree.html", "templates/"+page+".html")
		if err != nil {
			return nil, fmt.Errorf("web: templates: %w", err)
		}
		s.pages[page] = t
	}
	static, err := fs.Sub(assets, "static")
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.home)
	mux.HandleFunc("GET /doc/{source}/{path...}", s.doc)
	mux.HandleFunc("GET /search", s.search)
	mux.Handle("GET /static/", http.StripPrefix("/static/", noListing(http.FileServerFS(static))))
	mux.HandleFunc("/", s.notFound) // cualquier otra ruta
	return mux, nil
}

// noListing responde 404 a las carpetas en lugar de listarlas.
func noListing(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "" || strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// pageData son los datos que reciben las plantillas.
type pageData struct {
	ShowTree bool
	Tree     []*treeView
	Sources  []string // Fuentes y Tipos disponibles, para los filtros de la barra de búsqueda
	Types    []string

	Query   searchQuery
	Results []resultView
	Total   int // resultados totales; Results puede tener menos (ver maxResults)

	Doc         *library.Document
	HTML        template.HTML // Doc.HTML: lo genera el renderizador sin HTML crudo del Markdown
	Frontmatter []keyValue

	Message string // páginas de error
}

type keyValue struct{ Key, Value string }

// treeView es un nodo del árbol listo para pintar.
type treeView struct {
	Kind     string
	Name     string
	Path     string // ruta del Documento (solo kind doc)
	Href     string // ruta de la app del Documento (solo kind doc)
	Open     bool   // carpeta desplegada
	Active   bool   // es el Documento que se está viendo
	Children []*treeView
}

// isPartial indica si hay que devolver solo el fragmento de página. Las
// peticiones de htmx que restauran el historial (botón atrás sin caché)
// esperan la página completa.
func isPartial(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true" && r.Header.Get("HX-History-Restore-Request") != "true"
}

// render ejecuta la página: el layout completo o, si la pide htmx, el
// fragmento. Escribe en un búfer antes de responder para poder dar un 500 limpio
// si una plantilla falla.
func (s *server) render(w http.ResponseWriter, r *http.Request, status int, page string, data *pageData) {
	name := "layout"
	if isPartial(r) {
		name = "fragment"
	}
	var buf bytes.Buffer
	if err := s.pages[page].ExecuteTemplate(&buf, name, data); err != nil {
		log.Printf("web: template %s: %v", page, err)
		http.Error(w, "error interno", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Add("Vary", "HX-Request, HX-History-Restore-Request")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

// withTree carga el árbol de navegación si la respuesta es una página completa.
// Un fallo al cargarlo no tumba la página: se muestra sin árbol.
func (s *server) withTree(r *http.Request, data *pageData, activeSource, activePath string) {
	if isPartial(r) {
		return
	}
	nodes, err := s.lib.Tree(r.Context())
	if err != nil {
		log.Printf("web: tree: %v", err)
		return
	}
	data.ShowTree = true
	data.Tree, _ = buildTreeView(nodes, activeSource, activePath)
	data.Sources, data.Types = facets(nodes)
}

// facets devuelve las Fuentes y los Tipos presentes en el árbol, sin repetir y
// en el orden en que aparecen.
func facets(nodes []*library.TreeNode) (sources, types []string) {
	seen := map[string]bool{}
	for _, src := range nodes {
		sources = append(sources, src.Name)
		for _, typ := range src.Children {
			if !seen[typ.Name] {
				seen[typ.Name] = true
				types = append(types, typ.Name)
			}
		}
	}
	return sources, types
}

func (s *server) home(w http.ResponseWriter, r *http.Request) {
	data := &pageData{}
	s.withTree(r, data, "", "")
	s.render(w, r, http.StatusOK, "home", data)
}

func (s *server) doc(w http.ResponseWriter, r *http.Request) {
	source, relPath := r.PathValue("source"), r.PathValue("path")
	d, err := s.lib.Doc(r.Context(), source, relPath)
	if errors.Is(err, library.ErrNotFound) {
		s.renderNotFound(w, r, fmt.Sprintf("El documento «%s» no existe en la Fuente «%s».", relPath, source))
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	data := &pageData{
		Doc: &d,
		// d.HTML sale del renderizador, que no emite HTML crudo del Markdown.
		HTML:        template.HTML(d.HTML),
		Frontmatter: frontmatterRows(d.Frontmatter),
	}
	s.withTree(r, data, d.Source, d.Path)
	s.render(w, r, http.StatusOK, "doc", data)
}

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
	for k, val := range map[string]string{"q": q.Q, "source": q.Source, "type": q.Type, "spec": q.Spec} {
		if val != "" {
			v.Set(k, val)
		}
	}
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

// notFound atiende cualquier ruta que no es de la app. Como el servidor es de solo
// lectura, cualquier método distinto de GET/HEAD recibe un 405.
func (s *server) notFound(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	s.renderNotFound(w, r, "Esta página no existe.")
}

func (s *server) renderNotFound(w http.ResponseWriter, r *http.Request, message string) {
	data := &pageData{Message: message}
	s.withTree(r, data, "", "")
	s.render(w, r, http.StatusNotFound, "notfound", data)
}

// serverError registra el error y responde con una página genérica: el detalle
// no sale del servidor.
func (s *server) serverError(w http.ResponseWriter, r *http.Request, err error) {
	log.Printf("web: %s %s: %v", r.Method, r.URL.Path, err)
	s.render(w, r, http.StatusInternalServerError, "error", &pageData{})
}

// buildTreeView convierte el árbol de la fachada en nodos para pintar y marca
// el Documento activo. Devuelve también si algún nodo de la lista es el activo
// o contiene al activo (para saber qué carpetas desplegar).
func buildTreeView(nodes []*library.TreeNode, activeSource, activePath string) ([]*treeView, bool) {
	var out []*treeView
	anyActive := false
	for _, n := range nodes {
		v := &treeView{Kind: string(n.Kind), Name: n.Name}
		if n.Kind == library.NodeDoc {
			v.Path = n.Path
			v.Href = library.DocRoute(n.Source, n.Path)
			v.Active = n.Source == activeSource && n.Path == activePath
			anyActive = anyActive || v.Active
		} else {
			var childActive bool
			v.Children, childActive = buildTreeView(n.Children, activeSource, activePath)
			v.Open = childActive || n.Kind == library.NodeSource
			anyActive = anyActive || childActive
		}
		out = append(out, v)
	}
	return out, anyActive
}

// frontmatterRows ordena el frontmatter por clave y da a cada valor una forma
// legible: las listas se unen con comas y los mapas se muestran como JSON.
func frontmatterRows(fm map[string]any) []keyValue {
	keys := make([]string, 0, len(fm))
	for k := range fm {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	rows := make([]keyValue, 0, len(keys))
	for _, k := range keys {
		rows = append(rows, keyValue{Key: k, Value: formatValue(fm[k])})
	}
	return rows
}

func formatValue(v any) string {
	switch v := v.(type) {
	case nil:
		return ""
	case string:
		return v
	case []any:
		parts := make([]string, len(v))
		for i, e := range v {
			parts[i] = formatValue(e)
		}
		return strings.Join(parts, ", ")
	case map[string]any:
		b, err := json.Marshal(v)
		if err != nil {
			return fmt.Sprint(v)
		}
		return string(b)
	default:
		return fmt.Sprint(v)
	}
}
