package web

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dduyn/sparck/internal/library"
)

const (
	probeTimeout = 30 * time.Second
)

// providerLabels son las etiquetas de los Proveedores del catálogo: lo único
// del formulario que no sale de él. Sin etiqueta se muestra el id.
var providerLabels = map[string]string{
	"none":   "Ninguno (solo búsqueda por texto)",
	"openai": "OpenAI",
	"ollama": "Ollama (en tu equipo)",
	"other":  "Otro compatible con OpenAI",
}

func providerLabel(p library.Provider) string {
	if l, ok := providerLabels[p.ID]; ok {
		return l
	}
	return p.ID
}

func findProvider(id string) (library.Provider, bool) {
	for _, p := range library.Providers() {
		if p.ID == id {
			return p, true
		}
	}
	return library.Provider{}, false
}

type providerOption struct {
	Value, Label string
	Selected     bool
}

// embeddingsView son los datos del formulario del Proveedor.
type embeddingsView struct {
	Provider    library.Provider
	Options     []providerOption
	Endpoint    string
	Model       string
	KeyEnv      string
	KeyHint     string // últimos caracteres de la clave guardada; nunca la clave
	HasKey      bool
	CanList     bool
	Suggestions []string
	Errors      map[string]*fieldErr
	Saved       bool
}

// fieldErr es el error de un campo: el texto en castellano y el código cerrado
// de la validación.
type fieldErr struct{ Field, Code, Message string }

func (s *server) viewFromConfig(c library.EmbeddingsConfig) *embeddingsView {
	p := library.ProviderOf(c)
	if p.ID == "" {
		p = library.Providers()[0]
	}
	v := s.newEmbeddingsView(p)
	v.Endpoint, v.Model, v.KeyEnv = c.Endpoint, c.Model, c.APIKeyEnv
	if !p.AsksEndpoint {
		v.Endpoint = p.DefaultEndpoint
	}
	return v
}

// newEmbeddingsView prepara el formulario de un Proveedor con sus valores por defecto.
func (s *server) newEmbeddingsView(p library.Provider) *embeddingsView {
	v := &embeddingsView{Provider: p, Endpoint: p.DefaultEndpoint, Model: p.DefaultModel, Suggestions: p.Suggestions}
	for _, o := range library.Providers() {
		v.Options = append(v.Options, providerOption{Value: o.ID, Label: providerLabel(o), Selected: o.ID == p.ID})
	}
	if p.Credential != "" {
		k := s.lib.EmbeddingsKey(library.EmbeddingsConfig{APIKeyRef: p.Credential}, "")
		v.HasKey, v.KeyHint = k.Saved, k.Hint
	}
	v.CanList = p.CanList
	return v
}

// embeddingsForm es lo que el usuario envió.
type embeddingsForm struct {
	view *embeddingsView
	cfg  library.EmbeddingsConfig
	key  string // clave recién escrita (vacía: se conserva la guardada)
}

// readEmbeddings lee el formulario y construye la configuración. Si el
// Proveedor no está en el catálogo, devuelve ok = false con el error en la vista.
func (s *server) readEmbeddings(r *http.Request) (f embeddingsForm, ok bool) {
	p, found := findProvider(r.PostFormValue("provider"))
	if !found {
		p = library.Providers()[0]
	}
	f.view = s.newEmbeddingsView(p)
	f.view.Errors = map[string]*fieldErr{}
	if !found {
		f.view.Errors["provider"] = &fieldErr{"provider", "unknown", "La opción elegida no es válida."}
		return f, false
	}
	f.view.Model = strings.TrimSpace(r.PostFormValue("model"))
	f.view.KeyEnv = strings.TrimSpace(r.PostFormValue("api_key_env"))
	if p.AsksEndpoint {
		f.view.Endpoint = strings.TrimSpace(r.PostFormValue("endpoint"))
	}
	f.key = strings.TrimSpace(r.PostFormValue("api_key"))

	f.cfg = library.EmbeddingsConfig{Provider: p.Adapter, BatchSize: s.lib.Config().Embeddings.BatchSize}
	if p.Adapter == "none" {
		f.view.Model, f.view.Endpoint, f.view.KeyEnv = "", "", ""
		return f, true
	}
	f.cfg.Endpoint, f.cfg.Model = p.ConfigEndpoint(f.view.Endpoint), f.view.Model
	if p.AsksKey {
		f.cfg.APIKeyEnv = f.view.KeyEnv
		if f.key != "" || f.view.HasKey {
			f.cfg.APIKeyRef = p.Credential
		}
	}
	return f, true
}

// embeddingsMessage devuelve el texto en castellano de un error de la
// validación, según su campo y su código.
func embeddingsMessage(ee *library.EmbeddingsError) string {
	switch ee.Field + "/" + ee.Code {
	case "endpoint/required":
		return "Indica la dirección del servidor."
	case "model/required":
		return "Indica el modelo."
	case "key/env-empty":
		return "La variable de entorno " + ee.Env + " está vacía o no existe."
	case "provider/unknown":
		return "La opción elegida no es válida."
	}
	return "Pega una clave o indica una variable de entorno que la contenga."
}

// validate rellena los errores por campo y dice si el formulario es utilizable.
// Las reglas viven en el catálogo de Proveedores (la fachada las expone con
// ValidateProvider); aquí solo quedan los textos. withKey = false omite los
// de la clave (probar la conexión ya falla con su propio error).
func (s *server) validate(f *embeddingsForm, withKey bool) bool {
	v := f.view
	err := s.lib.ValidateProvider(v.Provider.ID, f.cfg, f.key)
	return setFieldErrors(v, err, withKey)
}

// setFieldErrors deja en v los errores de campo que contiene err y dice si no
// había ninguno.
func setFieldErrors(v *embeddingsView, err error, withKey bool) bool {
	for _, ee := range library.EmbeddingsErrors(err) {
		if ee.Field == "key" && !withKey {
			continue
		}
		if _, dup := v.Errors[ee.Field]; !dup {
			v.Errors[ee.Field] = &fieldErr{ee.Field, ee.Code, embeddingsMessage(ee)}
		}
	}
	return len(v.Errors) == 0
}

func (s *server) embeddingsSave(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulario no válido", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	f, ok := s.readEmbeddings(r)
	if !ok {
		s.renderSettingsWith(w, r, http.StatusUnprocessableEntity, f.view)
		return
	}
	cfg := s.lib.Config()
	cfg.Embeddings = f.cfg
	_, err := s.lib.Apply(context.WithoutCancel(r.Context()), cfg, library.ApplyOptions{
		ConfigPath: s.configFile.Path, ProviderID: f.view.Provider.ID, CredentialName: f.view.Provider.Credential, CredentialValue: f.key,
	})
	if len(library.EmbeddingsErrors(err)) > 0 {
		setFieldErrors(f.view, err, true) // la validación de Apply, la única
		s.renderSettingsWith(w, r, http.StatusUnprocessableEntity, f.view)
		return
	}
	if err != nil {
		log.Printf("web: apply embeddings: %v", err)
		f.view.Errors["provider"] = &fieldErr{"provider", "apply", applyFailure(err)}
		s.renderSettingsWith(w, r, http.StatusUnprocessableEntity, f.view)
		return
	}
	v := s.viewFromConfig(cfg.Embeddings)
	v.Saved = true
	w.Header().Set("HX-Trigger", statusRefreshEvent)
	s.renderSettingsWith(w, r, http.StatusOK, v)
}

// renderSettingsWith pinta /settings con el formulario del Proveedor dado y las
// Fuentes tal como están configuradas.
func (s *server) renderSettingsWith(w http.ResponseWriter, r *http.Request, status int, v *embeddingsView) {
	view := &settingsView{Rows: rowsFromConfig(s.lib.Config(), true), Embeddings: v}
	if len(view.Rows) == 0 {
		view.Rows = []sourceRow{blankRow(0, true)}
	}
	s.renderSettings(w, r, status, "settings", view)
}

// embeddingsFields devuelve los campos de una opción al cambiarla en el desplegable.
func (s *server) embeddingsFields(w http.ResponseWriter, r *http.Request) {
	p, ok := findProvider(r.URL.Query().Get("provider"))
	if !ok {
		p = library.Providers()[0]
	}
	s.renderPartial(w, "embeddings-fields", s.newEmbeddingsView(p))
}

type probeView struct {
	Kind    string // "ok" o "warn"
	Message string
	Options []string
	Models  bool
}

func (s *server) embeddingsTest(w http.ResponseWriter, r *http.Request) {
	f, ok := s.probeForm(w, r, "embedding-test", true)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), probeTimeout)
	defer cancel()
	if err := s.lib.TestEmbeddings(ctx, f.cfg, f.key); err != nil {
		s.renderPartial(w, "embedding-test", probeView{Kind: "warn", Message: describeProbeError(err, f)})
		return
	}
	s.renderPartial(w, "embedding-test", probeView{Kind: "ok", Message: "Funciona: el Proveedor responde y conoce el modelo."})
}

func (s *server) embeddingsModels(w http.ResponseWriter, r *http.Request) {
	f, ok := s.probeForm(w, r, "embedding-models", false)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), probeTimeout)
	defer cancel()
	models, err := s.lib.EmbeddingModels(ctx, f.cfg, f.key)
	if err != nil {
		s.renderPartial(w, "embedding-models", probeView{Kind: "warn", Message: describeProbeError(err, f)})
		return
	}
	s.renderPartial(w, "embedding-models", probeView{Kind: "ok", Options: models, Message: pluralModels(len(models))})
}

func pluralModels(n int) string {
	if n == 1 {
		return "1 modelo disponible."
	}
	return strconv.Itoa(n) + " modelos disponibles."
}

// fieldOrder es el orden de los campos del formulario, para mostrar siempre el
// mismo error cuando hay varios.
var fieldOrder = []string{"provider", "endpoint", "model", "key"}

// probeForm lee el formulario de una prueba y, si no sirve, responde con tmpl y
// el primer error. Probar la conexión valida los campos (validate); listar
// modelos no los necesita.
func (s *server) probeForm(w http.ResponseWriter, r *http.Request, tmpl string, validate bool) (embeddingsForm, bool) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulario no válido", http.StatusBadRequest)
		return embeddingsForm{}, false
	}
	f, ok := s.readEmbeddings(r)
	if ok && validate {
		s.validate(&f, false)
	}
	for _, field := range fieldOrder {
		if fe := f.view.Errors[field]; fe != nil {
			s.renderPartial(w, tmpl, probeView{Kind: "warn", Message: fe.Message})
			return f, false
		}
	}
	if f.view.Provider.Adapter == "none" {
		s.renderPartial(w, tmpl, probeView{Kind: "warn", Message: "Elige un Proveedor para probarlo."})
		return f, false
	}
	return f, true
}

// failureText es lo que la web dice de un fallo del Proveedor, igual en el
// estado y en «Probar conexión»: la causa y la ayuda que el catálogo da para
// ese Proveedor. Nunca incluye el texto del error, que podría traer una clave.
func failureText(cause library.Cause, p library.Provider, model string) string {
	var head string
	switch cause {
	case library.CauseUnreachable:
		head = "Sin conexión con el Proveedor."
	case library.CauseUnauthorized:
		head = "El Proveedor rechaza la clave."
	case library.CauseModelNotFound:
		head = "El Proveedor no conoce el modelo «" + model + "»."
	default:
		head = "El Proveedor ha respondido con un error."
	}
	if help := p.HelpFor(cause, model); help != "" {
		head += " " + help
	}
	return head
}

// describeProbeError explica en castellano por qué falló una prueba.
func describeProbeError(err error, f embeddingsForm) string {
	if errors.Is(err, library.ErrNoModelList) {
		return "Este Proveedor no ofrece la lista de modelos; escribe el nombre a mano."
	}
	cause := library.ClassifyError(err)
	if cause == library.CauseOther {
		// El detalle puede traer el cuerpo de la respuesta, que algunos Proveedores
		// rellenan con la petición (y su clave): se registra, pero no se muestra.
		log.Printf("web: embeddings probe: %v", err)
	}
	return failureText(cause, f.view.Provider, f.cfg.Model)
}

func (s *server) renderPartial(w http.ResponseWriter, name string, data any) {
	var buf bytes.Buffer
	if err := s.pages["settings"].ExecuteTemplate(&buf, name, data); err != nil {
		log.Printf("web: template %s: %v", name, err)
		http.Error(w, "error interno", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = buf.WriteTo(w)
}
