package web

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/dduyn/sparck/internal/library"
)

const (
	ollamaEndpoint = "http://localhost:11434"
	openAIHost     = "api.openai.com"
	probeTimeout   = 30 * time.Second
)

// preset es una opción preparada del Proveedor: rellena el endpoint y define qué
// campos se piden.
type preset struct {
	Value, Label string
	Provider     string // adaptador: "none", "ollama" u "openai"
	Endpoint     string // endpoint fijo o por defecto
	Model        string // modelo sugerido
	ShowEndpoint bool
	ShowKey      bool
	KeyRequired  bool
	// Credential es el nombre de su clave en credentials.json (y en api_key_ref):
	// cada opción guarda la suya, para no enviar a un Proveedor la clave de otro.
	Credential  string
	Suggestions []string // modelos conocidos, para los que no pueden listarse
}

var presets = []preset{
	{Value: "none", Label: "Ninguno (solo búsqueda por texto)", Provider: "none"},
	{Value: "github", Label: "GitHub Models (recomendada con Copilot)", Provider: "openai", Endpoint: library.GitHubModelsEndpoint,
		Model: "openai/text-embedding-3-small", ShowKey: true, KeyRequired: true, Credential: "github-models",
		Suggestions: []string{"openai/text-embedding-3-small", "openai/text-embedding-3-large"}},
	{Value: "openai", Label: "OpenAI", Provider: "openai", Model: "text-embedding-3-small", ShowKey: true, KeyRequired: true, Credential: "openai"},
	{Value: "ollama", Label: "Ollama (en tu equipo)", Provider: "ollama", Endpoint: ollamaEndpoint, Model: "nomic-embed-text", ShowEndpoint: true},
	{Value: "other", Label: "Otro compatible con OpenAI", Provider: "openai", ShowEndpoint: true, ShowKey: true, Credential: "openai-compatible"},
}

func findPreset(value string) (preset, bool) {
	for _, p := range presets {
		if p.Value == value {
			return p, true
		}
	}
	return preset{}, false
}

// presetOf deduce la opción preparada de una configuración guardada.
func presetOf(c library.EmbeddingsConfig) string {
	switch c.Provider {
	case "", "none":
		return "none"
	case "ollama":
		return "ollama"
	}
	u, err := url.Parse(c.Endpoint)
	switch {
	case c.Endpoint == "" || (err == nil && u.Hostname() == openAIHost):
		return "openai"
	case err == nil && library.IsGitHubModels(c.Endpoint):
		return "github"
	}
	return "other"
}

type presetOption struct {
	Value, Label string
	Selected     bool
}

// embeddingsView son los datos del formulario del Proveedor.
type embeddingsView struct {
	Preset      preset
	Options     []presetOption
	Endpoint    string
	Model       string
	KeyEnv      string
	KeyHint     string // últimos caracteres de la clave guardada; nunca la clave
	HasKey      bool
	CanList     bool
	Suggestions []string
	Errors      map[string]string
	Saved       bool
}

func (s *server) viewFromConfig(c library.EmbeddingsConfig) *embeddingsView {
	p, _ := findPreset(presetOf(c))
	v := s.newEmbeddingsView(p)
	v.Endpoint, v.Model, v.KeyEnv = c.Endpoint, c.Model, c.APIKeyEnv
	if p.Endpoint != "" && !p.ShowEndpoint {
		v.Endpoint = p.Endpoint
	}
	return v
}

// newEmbeddingsView prepara el formulario de una opción con sus valores por defecto.
func (s *server) newEmbeddingsView(p preset) *embeddingsView {
	v := &embeddingsView{Preset: p, Endpoint: p.Endpoint, Model: p.Model, Suggestions: p.Suggestions}
	for _, o := range presets {
		v.Options = append(v.Options, presetOption{Value: o.Value, Label: o.Label, Selected: o.Value == p.Value})
	}
	if p.Credential != "" {
		v.HasKey = s.lib.HasCredential(p.Credential)
		v.KeyHint = s.lib.CredentialHint(p.Credential)
	}
	v.CanList = library.CanListModels(library.EmbeddingsConfig{Provider: p.Provider, Endpoint: p.Endpoint})
	return v
}

// embeddingsForm es lo que el usuario envió.
type embeddingsForm struct {
	view *embeddingsView
	cfg  library.EmbeddingsConfig
	key  string // clave recién escrita (vacía: se conserva la guardada)
}

// readEmbeddings lee el formulario y construye la configuración. Si la opción
// no existe, devuelve ok = false con el error en la vista.
func (s *server) readEmbeddings(r *http.Request) (f embeddingsForm, ok bool) {
	p, found := findPreset(r.PostFormValue("preset"))
	if !found {
		p = presets[0]
	}
	f.view = s.newEmbeddingsView(p)
	f.view.Errors = map[string]string{}
	if !found {
		f.view.Errors["preset"] = "La opción elegida no es válida."
		return f, false
	}
	f.view.Model = strings.TrimSpace(r.PostFormValue("model"))
	f.view.KeyEnv = strings.TrimSpace(r.PostFormValue("api_key_env"))
	if p.ShowEndpoint {
		f.view.Endpoint = strings.TrimSpace(r.PostFormValue("endpoint"))
	}
	f.key = strings.TrimSpace(r.PostFormValue("api_key"))

	f.cfg = library.EmbeddingsConfig{Provider: p.Provider, BatchSize: s.lib.Config().Embeddings.BatchSize}
	if p.Provider == "none" {
		f.view.Model, f.view.Endpoint, f.view.KeyEnv = "", "", ""
		return f, true
	}
	f.cfg.Endpoint, f.cfg.Model = f.view.Endpoint, f.view.Model
	if p.ShowKey {
		f.cfg.APIKeyEnv = f.view.KeyEnv
		if f.key != "" || f.view.HasKey {
			f.cfg.APIKeyRef = p.Credential
		}
	}
	return f, true
}

// validate rellena los errores por campo y dice si el formulario es utilizable.
// Las reglas de la configuración viven en la fachada (ValidateEmbeddings); aquí
// solo quedan las de la opción elegida y los textos. withKey = false las omite
// para la clave (probar la conexión ya falla con su propio error).
func (s *server) validate(f *embeddingsForm, withKey bool) bool {
	p, v := f.view.Preset, f.view
	if p.Provider == "none" {
		return true
	}
	if p.Value == "other" && v.Endpoint == "" {
		v.Errors["endpoint"] = "Indica la dirección del servidor."
	}
	var ee *library.EmbeddingsError
	if err := s.lib.ValidateEmbeddings(f.cfg, f.key); errors.As(err, &ee) {
		switch {
		case ee.Field == "model":
			v.Errors["model"] = "Indica el modelo."
		case ee.Field == "key" && withKey && ee.Code == "env-empty":
			v.Errors["key"] = "La variable de entorno " + ee.Env + " está vacía o no existe."
		case ee.Field == "key" && withKey:
			v.Errors["key"] = "Pega una clave o indica una variable de entorno que la contenga."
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
	if !ok || !s.validate(&f, true) {
		s.renderSettingsWith(w, r, http.StatusUnprocessableEntity, f.view)
		return
	}
	cfg := s.lib.Config()
	cfg.Embeddings = f.cfg
	_, err := s.lib.Apply(context.WithoutCancel(r.Context()), cfg, library.ApplyOptions{
		ConfigPath: s.configFile.Path, CredentialName: f.view.Preset.Credential, CredentialValue: f.key,
	})
	if err != nil {
		log.Printf("web: apply embeddings: %v", err)
		f.view.Errors["preset"] = "No se pudo aplicar esta configuración; el archivo de configuración no ha cambiado. El detalle está en el registro de Sparck."
		if errors.Is(err, library.ErrConfigNotSaved) {
			f.view.Errors["preset"] = "La configuración se ha aplicado, pero no se pudo guardar en el archivo: al reiniciar Sparck se perderá. El detalle está en el registro de Sparck."
		}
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
	p, ok := findPreset(r.URL.Query().Get("preset"))
	if !ok {
		p = presets[0]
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
var fieldOrder = []string{"preset", "endpoint", "model", "key"}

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
		if msg := f.view.Errors[field]; msg != "" {
			s.renderPartial(w, tmpl, probeView{Kind: "warn", Message: msg})
			return f, false
		}
	}
	if f.view.Preset.Provider == "none" {
		s.renderPartial(w, tmpl, probeView{Kind: "warn", Message: "Elige un Proveedor para probarlo."})
		return f, false
	}
	return f, true
}

// describeProbeError explica en castellano por qué falló una prueba. Nunca
// incluye el texto del error, que podría contener una clave.
func describeProbeError(err error, f embeddingsForm) string {
	switch {
	case errors.Is(err, library.ErrUnreachable):
		return "No se puede conectar con el Proveedor. Comprueba la dirección y tu conexión."
	case errors.Is(err, library.ErrUnauthorized):
		msg := "El Proveedor rechaza la clave. Comprueba que es correcta y que no ha caducado."
		if f.view.Preset.Value == "github" {
			msg += " El token necesita el permiso models:read."
		}
		return msg
	case errors.Is(err, library.ErrModelNotFound):
		msg := "El Proveedor no conoce el modelo «" + f.cfg.Model + "»."
		if f.view.Preset.ShowEndpoint {
			msg += " Si el nombre es correcto, revisa la dirección del servidor: puede que no sea la de su API."
		}
		return msg
	case errors.Is(err, library.ErrNoModelList):
		return "Este Proveedor no ofrece la lista de modelos; escribe el nombre a mano."
	}
	// El detalle puede traer el cuerpo de la respuesta, que algunos Proveedores
	// rellenan con la petición (y su clave): se registra, pero no se muestra.
	log.Printf("web: embeddings probe: %v", err)
	return "El Proveedor ha respondido con un error. Revisa la dirección, el modelo y la clave; el detalle está en el registro de Sparck."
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
