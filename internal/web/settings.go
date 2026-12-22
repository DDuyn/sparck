package web

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/dduyn/sparck/internal/library"
)

// Option configura el servidor web.
type Option func(*server)

// WithConfigFile indica el archivo de configuración en uso: es donde guardan los
// formularios de /settings y /welcome. Sin él, los cambios se aplican pero no
// se escriben en disco.
func WithConfigFile(f library.ConfigFile) Option { return func(s *server) { s.configFile = f } }

// FolderPicker abre el selector de carpetas del sistema; la web solo lo usa si
// está disponible y la petición viene del propio ordenador. Pick devuelve
// picked=false si la persona cancela el diálogo.
type FolderPicker interface {
	Available() bool
	Pick(ctx context.Context, initial string) (path string, picked bool, err error)
}

// WithFolderPicker activa el botón «Elegir carpeta…» con el selector dado.
func WithFolderPicker(p FolderPicker) Option { return func(s *server) { s.picker = p } }

// statusRefreshEvent lo emite una respuesta de htmx para que el indicador de
// estado se actualice sin esperar a su sondeo.
const statusRefreshEvent = "sparck:refresh-status"

// sourceRow es una Fuente del formulario.
type sourceRow struct {
	Index    int
	Name     string
	Path     string
	Include  string // una expresión por línea
	Exclude  string
	Errors   map[string]string // por campo ("name", "path")
	Advanced bool              // muestra include/exclude y «Quitar»
	OOB      bool              // el campo de nombre o de ruta se devuelve como swap fuera de banda
	CanPick  bool              // muestra «Elegir carpeta…»
}

// settingsView son los datos de /settings y /welcome.
type settingsView struct {
	File           string
	HasComments    bool
	Saved          bool
	Error          string // fallo al aplicar o guardar que no es de un campo
	Rows           []sourceRow
	Provider       *cardView // el Proveedor vigente; solo en /settings
	Librarian      *cardView // el del Bibliotecario; solo en /settings
	LibrarianModel string    // el modelo del Bibliotecario
}

// previewView es el parcial que acompaña a cada ruta mientras se escribe.
type previewView struct {
	Row     int
	Message string
	Kind    string // "ok", "warn" o ""
	Name    *sourceRow
	Path    *sourceRow // la ruta elegida con el selector, como swap fuera de banda
}

func (s *server) welcome(w http.ResponseWriter, r *http.Request) {
	if len(s.lib.Config().Sources) > 0 {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s.renderSettings(w, r, http.StatusOK, "welcome", &settingsView{Rows: []sourceRow{blankRow(0, false)}})
}

func (s *server) welcomeSave(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulario no válido", http.StatusBadRequest)
		return
	}
	rows := formRows(r, -1)
	for i := range rows {
		rows[i].Advanced = false
	}
	if len(rows) == 0 {
		rows = []sourceRow{blankRow(0, false)}
		rows[0].Errors = map[string]string{"path": fieldMessages["path/required"]}
		s.renderSettings(w, r, http.StatusUnprocessableEntity, "welcome", &settingsView{Rows: rows})
		return
	}
	// La bienvenida añade a lo que haya, sin tocar las Fuentes ya configuradas.
	existing := rowsFromConfig(s.lib.Config(), false)
	view := &settingsView{Rows: append(existing, reindex(rows, len(existing))...)}
	if !s.save(w, r, "welcome", view) {
		return
	}
	w.Header().Set("HX-Trigger", statusRefreshEvent)
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Set("HX-Redirect", "/welcome/embeddings")
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, "/welcome/embeddings", http.StatusSeeOther)
}

func (s *server) settings(w http.ResponseWriter, r *http.Request) {
	view := &settingsView{Rows: rowsFromConfig(s.lib.Config(), true)}
	if len(view.Rows) == 0 {
		view.Rows = []sourceRow{blankRow(0, true)}
	}
	s.renderSettings(w, r, http.StatusOK, "settings", view)
}

func (s *server) settingsSave(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulario no válido", http.StatusBadRequest)
		return
	}
	remove := -1
	if v, err := strconv.Atoi(r.PostFormValue("remove")); err == nil {
		remove = v
	}
	view := &settingsView{Rows: formRows(r, remove)}
	if r.PostFormValue("action") == "add" {
		view.Rows = append(view.Rows, blankRow(len(view.Rows), true))
		s.renderSettings(w, r, http.StatusOK, "settings", view)
		return
	}
	if !s.save(w, r, "settings", view) {
		return
	}
	view.Saved = true
	if len(view.Rows) == 0 {
		view.Rows = []sourceRow{blankRow(0, true)}
	}
	w.Header().Set("HX-Trigger", statusRefreshEvent)
	s.renderSettings(w, r, http.StatusOK, "settings", view)
}

// save valida las Fuentes de view, las aplica y solo entonces las escribe en el YAML. Si algo
// falla ya ha respondido (con los errores junto a sus campos) y devuelve false.
func (s *server) save(w http.ResponseWriter, r *http.Request, page string, view *settingsView) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	cfg := s.lib.Config()
	cfg.Sources = nil
	for i := range view.Rows {
		view.Rows[i].Index = i
		cfg.Sources = append(cfg.Sources, library.SourceConfig{
			Name: view.Rows[i].Name, Path: view.Rows[i].Path,
			Include: lines(view.Rows[i].Include), Exclude: lines(view.Rows[i].Exclude),
		})
	}
	// Valida, aplica y solo entonces escribe el YAML. El indexado no debe
	// cortarse si el navegador cierra la conexión.
	_, err := s.lib.Apply(context.WithoutCancel(r.Context()), cfg, library.ApplyOptions{ConfigPath: s.configFile.Path})
	if fes := library.FieldErrors(err); len(fes) > 0 {
		for _, fe := range fes {
			row := &view.Rows[fe.Source]
			if row.Errors == nil {
				row.Errors = map[string]string{}
			}
			row.Errors[fe.Field] = fieldMessages[fe.Field+"/"+fe.Code]
		}
		s.renderSettings(w, r, http.StatusUnprocessableEntity, page, view)
		return false
	} else if err != nil {
		log.Printf("web: apply sources: %v", err)
		view.Error = applyFailure(err)
		s.renderSettings(w, r, http.StatusUnprocessableEntity, page, view)
		return false
	}
	return true
}

// applyFailure explica en castellano un fallo de Apply que no es de un campo.
// No incluye el texto del error, que va al registro.
func applyFailure(err error) string {
	if errors.Is(err, library.ErrConfigNotSaved) {
		return "La configuración se ha aplicado, pero no se pudo guardar en el archivo: al reiniciar Sparck se perderá. El detalle está en el registro de Sparck."
	}
	return "No se pudo aplicar esta configuración; el archivo de configuración no ha cambiado. El detalle está en el registro de Sparck."
}

var fieldMessages = map[string]string{
	"name/required":        "Indica un nombre.",
	"name/slash":           "El nombre no puede contener «/».",
	"name/duplicate":       "Ya hay otra Fuente con este nombre.",
	"path/required":        "Indica la carpeta.",
	"path/not-a-directory": "La carpeta no existe o no es una carpeta.",
}

// preview responde a cada cambio de ruta: si existe, si es una carpeta y
// cuántos Documentos tendría; y, si el nombre está vacío, lo propone.
func (s *server) preview(w http.ResponseWriter, r *http.Request) {
	row, _ := strconv.Atoi(r.URL.Query().Get("row"))
	q := r.URL.Query()
	v := pathPreview(row, normalizePath(q.Get("path")), q.Get("name"), q.Get("include"), q.Get("exclude"))
	s.renderPreview(w, v)
}

// pathPreview valida una ruta: si existe, si es una carpeta y cuántos
// Documentos tendría; y, si el nombre está vacío, lo propone.
func pathPreview(row int, path, name, include, exclude string) previewView {
	v := previewView{Row: row}
	if path == "" {
		return v
	}
	p := library.PreviewSource(path, lines(include), lines(exclude))
	switch {
	case !p.Exists:
		v.Message, v.Kind = "La carpeta no existe.", "warn"
	case !p.IsDir:
		v.Message, v.Kind = "La ruta existe pero no es una carpeta.", "warn"
	default:
		v.Message, v.Kind = "Carpeta encontrada · "+countText(p), "ok"
		if strings.TrimSpace(name) == "" {
			v.Name = &sourceRow{Index: row, Name: filepath.Base(path), OOB: true}
		}
	}
	return v
}

func (s *server) renderPreview(w http.ResponseWriter, v previewView) {
	var buf bytes.Buffer
	if err := s.pages["settings"].ExecuteTemplate(&buf, "preview", v); err != nil {
		log.Printf("web: template preview: %v", err)
		http.Error(w, "error interno", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = buf.WriteTo(w)
}

// pickFolder abre el selector del sistema y devuelve la carpeta elegida como el
// parcial de la vista previa más el campo de ruta relleno.
func (s *server) pickFolder(w http.ResponseWriter, r *http.Request) {
	if !s.canPick(r) {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulario no válido", http.StatusBadRequest)
		return
	}
	row, _ := strconv.Atoi(r.PostFormValue("row"))
	// Solo un diálogo a la vez en todo el servidor.
	if !s.picking.CompareAndSwap(false, true) {
		s.renderPreview(w, previewView{Row: row, Message: "Ya hay un selector abierto", Kind: "warn"})
		return
	}
	defer s.picking.Store(false)
	path, picked, err := s.picker.Pick(r.Context(), s.initialFolder(normalizePath(r.PostFormValue("path"))))
	if err != nil {
		log.Printf("web: pick folder: %v", err)
		s.renderPreview(w, previewView{Row: row, Message: "No se pudo abrir el selector; escribe la ruta", Kind: "warn"})
		return
	}
	if !picked {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	v := pathPreview(row, path, r.PostFormValue("name"), r.PostFormValue("include"), r.PostFormValue("exclude"))
	v.Path = &sourceRow{Index: row, Path: path, OOB: true, CanPick: true}
	s.renderPreview(w, v)
}

// initialFolder es donde se abre el diálogo: la carpeta del campo si existe y
// es una carpeta; si no, la carpeta personal.
func (s *server) initialFolder(path string) string {
	if path != "" {
		if p := library.PreviewSource(path, nil, nil); p.Exists && p.IsDir {
			return path
		}
	}
	home, _ := os.UserHomeDir()
	return home
}

// canPick dice si se ofrece el selector a esta petición: hay selector
// disponible y la petición viene del propio ordenador.
func (s *server) canPick(r *http.Request) bool {
	return s.picker != nil && s.picker.Available() && isLoopback(r.RemoteAddr)
}

func countText(p library.SourcePreview) string {
	n := strconv.Itoa(p.Markdown)
	if p.Truncated {
		return "más de " + n + " documentos"
	}
	if p.Markdown == 1 {
		return "1 documento"
	}
	return n + " documentos"
}

func (s *server) renderSettings(w http.ResponseWriter, r *http.Request, status int, page string, view *settingsView) {
	view.File = s.configFile.Path
	if page == "settings" {
		view.Provider = s.currentCard(r, library.ForEmbeddings)
		view.Librarian = s.currentCard(r, library.ForLibrarian)
		view.LibrarianModel = s.lib.Librarian().Model
	}
	if s.configFile.Path != "" {
		has, err := library.ConfigHasComments(s.configFile.Path)
		if err != nil {
			log.Printf("web: settings: %v", err)
		}
		view.HasComments = has
	}
	if s.canPick(r) {
		for i := range view.Rows {
			view.Rows[i].CanPick = true
		}
	}
	data := &pageData{Settings: view}
	s.withTree(r, data, "", "")
	s.render(w, r, status, page, data)
}

// formRows lee las Fuentes del formulario: los campos name, path, include y
// exclude se repiten, uno por fila. Se descarta la fila remove y las que no
// tienen ni nombre ni ruta. Un nombre vacío se propone a partir de la carpeta.
func formRows(r *http.Request, remove int) []sourceRow {
	names, paths := r.PostForm["name"], r.PostForm["path"]
	at := func(vals []string, i int) string {
		if i < len(vals) {
			return vals[i]
		}
		return ""
	}
	var rows []sourceRow
	for i := range max(len(names), len(paths)) {
		if i == remove {
			continue
		}
		name, path := strings.TrimSpace(at(names, i)), normalizePath(at(paths, i))
		if name == "" && path == "" {
			continue
		}
		if name == "" && path != "" {
			name = filepath.Base(path)
		}
		rows = append(rows, sourceRow{
			Index: len(rows), Name: name, Path: path, Advanced: true,
			Include: at(r.PostForm["include"], i), Exclude: at(r.PostForm["exclude"], i),
		})
	}
	return rows
}

func rowsFromConfig(cfg library.Config, advanced bool) []sourceRow {
	var rows []sourceRow
	for i, src := range cfg.Sources {
		rows = append(rows, sourceRow{
			Index: i, Name: src.Name, Path: src.Path, Advanced: advanced,
			Include: strings.Join(src.Include, "\n"), Exclude: strings.Join(src.Exclude, "\n"),
		})
	}
	return rows
}

func reindex(rows []sourceRow, from int) []sourceRow {
	for i := range rows {
		rows[i].Index = from + i
	}
	return rows
}

func blankRow(i int, advanced bool) sourceRow {
	return sourceRow{Index: i, Include: "**/*.md", Advanced: advanced}
}

// normalizePath limpia lo que suele venir al pegar una ruta (espacios, comillas)
// y la hace absoluta: el YAML resuelve las relativas respecto al archivo de
// configuración, no a la carpeta desde la que se arrancó Sparck.
func normalizePath(p string) string {
	p = strings.Trim(strings.TrimSpace(p), `"'`)
	if p == "" {
		return ""
	}
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

// lines separa un texto en líneas no vacías.
func lines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}
