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
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/dduyn/sparck/internal/library"
	"github.com/dduyn/sparck/internal/version"
)

//go:embed templates static
var assets embed.FS

// Library es lo que la web necesita de la biblioteca.
type Library interface {
	Tree(ctx context.Context) ([]*library.TreeNode, error)
	Doc(ctx context.Context, source, relPath string) (library.Document, error)
	Search(ctx context.Context, query string, filters ...library.Filter) ([]library.Result, error)
	Specs(ctx context.Context) ([]library.SpecGroup, error)
	Overview(ctx context.Context) (library.Overview, error)
	Status(ctx context.Context) (library.Status, error)
	Librarian() library.LibrarianInfo
	Ask(ctx context.Context, question string, c library.Conversation, progress library.Progress, filters ...library.Filter) (library.Answer, error)
	SavedTurns(ctx context.Context, number int64) ([]library.SavedTurn, error)
	Conversations(ctx context.Context) ([]library.ConversationSummary, error)
	DeleteConversation(ctx context.Context, number int64) error
	DeleteConversations(ctx context.Context) error
	CitationHrefs(ctx context.Context, passages []library.Passage) ([]string, error)
	Config() library.Config
	Apply(ctx context.Context, cfg library.Config, o library.ApplyOptions) (library.IndexReport, error)
	ValidateProvider(id string, c library.EmbeddingsConfig, key string) error
	EmbeddingsKey(c library.EmbeddingsConfig, typed string) library.KeyState
	LibrarianKey(c library.LibrarianConfig, typed string) library.KeyState
	TestEmbeddings(ctx context.Context, c library.EmbeddingsConfig, key string) error
	EmbeddingModels(ctx context.Context, c library.EmbeddingsConfig, key string) ([]string, error)
	LibrarianModels(ctx context.Context, c library.LibrarianConfig, key string) ([]string, error)
}

func init() {
	// Los tipos de las extensiones de recursos (scripts, estilos, fuentes, iconos) no deben depender del registro de
	// Windows, que a veces sirve .js como text/plain.
	_ = mime.AddExtensionType(".js", "text/javascript; charset=utf-8")
	_ = mime.AddExtensionType(".css", "text/css; charset=utf-8")
	_ = mime.AddExtensionType(".woff2", "font/woff2")
	_ = mime.AddExtensionType(".svg", "image/svg+xml")
}

type server struct {
	lib        Library
	configFile library.ConfigFile
	picker     FolderPicker                  // nil = sin selector de carpetas
	picking    atomic.Bool                   // hay un diálogo de carpeta abierto
	mu         sync.Mutex                    // serializa los guardados de la configuración
	pages      map[string]*template.Template // por página: layout + parciales + la página
}

// New construye el manejador HTTP de la web sobre lib.
func New(lib Library, addr string, opts ...Option) (http.Handler, error) {
	s := &server{lib: lib, pages: map[string]*template.Template{}}
	for _, opt := range opts {
		opt(s)
	}
	for _, page := range []string{"doc", "home", "specs", "search", "notfound", "error", "status", "settings", "welcome", "providers", "provider", "ask"} {
		t, err := template.New(page).Funcs(template.FuncMap{"version": func() string { return version.Version }, "deletion": deletion, "fullDeletion": fullDeletion, "typeIcon": typeIcon, "typeClass": typeClass, "nodeIcon": nodeIcon, "card": newCard, "select": newSelect, "characters": func() []character { return characters }}).ParseFS(assets, "templates/layout.html", "templates/icons.html", "templates/tree.html", "templates/card.html", "templates/characters.html", "templates/select.html", "templates/sourcerow.html", "templates/embeddings.html", "templates/askform.html", "templates/"+page+".html")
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
	mux.HandleFunc("GET /specs", s.specs)
	mux.HandleFunc("GET /status", s.status)
	mux.HandleFunc("GET /ask", s.askPage)
	mux.HandleFunc("GET /ask/panel", s.askPanel)
	mux.HandleFunc("GET /ask/{number}", s.savedConversation)
	mux.HandleFunc("POST /ask", s.ask)
	mux.HandleFunc("POST /ask/{number}/delete", s.deleteConversation)
	mux.HandleFunc("POST /ask/delete", s.deleteConversations)
	mux.HandleFunc("GET /welcome", s.welcome)
	mux.HandleFunc("POST /welcome", s.welcomeSave)
	mux.HandleFunc("GET /settings", s.settings)
	mux.HandleFunc("POST /settings", s.settingsSave)
	mux.HandleFunc("GET /settings/preview", s.preview)
	mux.HandleFunc("POST /settings/pick-folder", s.pickFolder)
	mux.HandleFunc("POST /settings/embeddings", s.embeddingsSave)
	mux.HandleFunc("GET /settings/embeddings", s.embeddingsCatalog)
	mux.HandleFunc("GET /settings/embeddings/{provider}", s.embeddingsDetail)
	mux.HandleFunc("POST /settings/librarian", s.librarianSave)
	mux.HandleFunc("POST /settings/librarian/character", s.chooseCharacter)
	mux.HandleFunc("POST /settings/librarian/check", s.librarianCheck)
	mux.HandleFunc("GET /settings/librarian", s.librarianCatalog)
	mux.HandleFunc("GET /settings/librarian/{provider}", s.librarianDetail)
	mux.HandleFunc("GET /welcome/embeddings", s.welcomeCatalog)
	mux.HandleFunc("GET /welcome/embeddings/{provider}", s.welcomeDetail)
	mux.HandleFunc("GET /welcome/librarian", s.welcomeLibrarianCatalog)
	mux.HandleFunc("GET /welcome/librarian/{provider}", s.welcomeLibrarianDetail)
	mux.HandleFunc("POST /settings/embeddings/test", s.embeddingsTest)
	mux.HandleFunc("POST /settings/embeddings/check", s.embeddingsCheck)
	mux.HandleFunc("GET /settings/embeddings/progress", s.embeddingsProgress)
	mux.Handle("GET /static/", http.StripPrefix("/static/", noListing(http.FileServerFS(static))))
	mux.HandleFunc("/", s.notFound) // cualquier otra ruta
	return protect(addr, mux), nil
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
	Character string // id del Personaje elegido
	ShowTree  bool
	Tree      []*treeView
	Sources   []string // Fuentes y Tipos disponibles, para los filtros de la barra de búsqueda
	Types     []string

	Query   searchQuery
	Results []resultView
	Total   int // resultados totales; Results puede tener menos (ver maxResults)

	Doc         *library.Document
	HTML        template.HTML // Doc.HTML: lo genera el renderizador sin HTML crudo del Markdown
	Frontmatter []keyValue

	Summaries []library.SourceSummary // inicio: resumen por Fuente
	Recent    []recentView            // inicio: modificados recientemente
	Empty     bool                    // inicio: no hay ningún documento indexado
	Settings  *settingsView           // /settings y /welcome
	Catalog   *catalogView            // /settings/<propósito>
	Detail    *providerView           // /settings/<propósito>/<proveedor>
	Specs     []specView
	Ask       *askView  // /ask
	Backlinks []docLink // documento: quién lo enlaza

	Message string // páginas de error
}

type keyValue struct{ Key, Value string }

// typeIcons es la tabla fija de iconos por Tipo conocido. Cualquier otro Tipo
// (definido por la configuración) usa el de doc.
var typeIcons = map[string]string{
	"constitution":  "scroll",
	"spec":          "layers",
	"plan":          "map",
	"tasks":         "tasks",
	"spec-artifact": "file",
	"skill":         "zap",
	"doc":           "file",
	"adr":           "adr",
	"ticket":        "ticket",
}

// typeIcon devuelve el nombre del icono de un Tipo.
func typeIcon(t string) string {
	if icon, ok := typeIcons[t]; ok {
		return icon
	}
	return typeIcons["doc"]
}

// typeClass devuelve el sufijo de clase de color de un Tipo: el propio si es
// conocido y, si no, "doc".
func typeClass(t string) string {
	if _, ok := typeIcons[t]; ok {
		return t
	}
	return "doc"
}

// nodeIcon devuelve el icono de un nodo de carpeta del árbol: el de su Tipo,
// el de la Fuente o el de carpeta.
func nodeIcon(n *treeView) string {
	switch n.Kind {
	case string(library.NodeSource):
		return "source"
	case string(library.NodeType):
		return typeIcon(n.Name)
	}
	return "folder"
}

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
	data.Character = characterOf(r)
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
		Backlinks:   docLinks(d.Backlinks),
	}
	s.withTree(r, data, d.Source, d.Path)
	s.render(w, r, http.StatusOK, "doc", data)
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
	s.failure(w, r, err, "")
}

// failure es serverError diciendo en message qué no se ha podido hacer; vacío,
// el texto genérico.
func (s *server) failure(w http.ResponseWriter, r *http.Request, err error, message string) {
	log.Printf("web: %s %s: %v", r.Method, r.URL.Path, err)
	s.render(w, r, http.StatusInternalServerError, "error", &pageData{Message: message})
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
