package web

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/dduyn/sparck/internal/library"
)

const (
	probeTimeout = 30 * time.Second
	// otherModel es el valor de la opción «Otro…» de la lista de modelos; el
	// nombre escrito va en model_other.
	otherModel = "__other"
)

// providerView son los datos del formulario del Proveedor.
type providerView struct {
	Purpose     library.Purpose
	Provider    library.Provider
	Info        providerInfo
	Endpoint    string
	Model       string
	KeyEnv      string
	KeyHint     string // últimos caracteres de la clave guardada; nunca la clave
	HasKey      bool
	CanList     bool
	Suggestions []string
	// Listed dice que se comprobó el Proveedor y Models es su lista; sin
	// comprobar (o si falló), el paso «Modelo» ofrece las sugerencias.
	Listed     bool
	Models     []string
	CheckReady bool // al abrir, la comprobación se pide sola
	Errors     map[string]*fieldErr
	Saved      bool
	// Welcome dice que el detalle se muestra en un paso de la bienvenida.
	Welcome bool
	// Configured dice que este Proveedor es el de la configuración vigente
	// (y no es «Solo texto», que es lo que hay sin elegir nada).
	Configured bool
	// Progress es el avance del cálculo tras guardar; nil sin Proveedor.
	Progress *progressView
}

// progressView es el avance del cálculo de vectores en la tarjeta de «Activado».
type progressView struct {
	Embedded, Total int
	Failure         string // la causa del fallo con la ayuda del catálogo
}

// Done dice que no queda ningún Fragmento sin vector.
func (p *progressView) Done() bool { return p.Embedded >= p.Total }

// progress lee el avance del estado; nil si no hay Proveedor activo.
func (s *server) progress(r *http.Request) *progressView {
	st, err := s.lib.Status(r.Context())
	if err != nil {
		log.Printf("web: status: %v", err)
		return nil
	}
	es := st.Embeddings
	if !es.Enabled {
		return nil
	}
	p := &progressView{Embedded: es.Embedded, Total: es.Embedded + es.Pending}
	if es.Cause != "" {
		prov, _ := library.Lookup(es.Provider)
		p.Failure = failureText(es.Cause, prov, es.Model)
	}
	return p
}

// embeddingsProgress es el parcial del avance, que la tarjeta pide mientras calcula.
func (s *server) embeddingsProgress(w http.ResponseWriter, r *http.Request) {
	s.renderPartial(w, "embedding-progress", s.progress(r))
}

// Base es la ruta del catálogo de Proveedores del contexto.
func (v *providerView) Base() string { return providersBase(v.Purpose, v.Welcome) }

// Action es la ruta donde se guarda el formulario; «Comprobar» cuelga de ella.
func (v *providerView) Action() string { return providersBase(v.Purpose, false) }

// Librarian dice si el formulario es el del Bibliotecario.
func (v *providerView) Librarian() bool { return v.Purpose == library.ForLibrarian }

func providersBase(purpose library.Purpose, welcome bool) string {
	if welcome {
		return "/welcome/" + string(purpose)
	}
	return "/settings/" + string(purpose)
}

// isWelcome lee el campo de contexto del formulario; un valor desconocido es Ajustes.
func isWelcome(r *http.Request) bool { return r.PostFormValue("context") == "welcome" }

// fieldErr es el error de un campo: el texto en castellano y el código cerrado
// de la validación.
type fieldErr struct{ Field, Code, Message string }

func (s *server) viewFromConfig(purpose library.Purpose, c library.EmbeddingsConfig) *providerView {
	p := library.ProviderOf(c)
	if p.ID == "" {
		p = library.Providers()[0]
	}
	v := s.newProviderView(purpose, p)
	v.Endpoint, v.Model, v.KeyEnv = c.Endpoint, c.Model, c.APIKeyEnv
	if !p.AsksEndpoint {
		v.Endpoint = p.DefaultEndpoint
	}
	return v
}

// newProviderView prepara el formulario de un Proveedor con sus valores por defecto.
func (s *server) newProviderView(purpose library.Purpose, p library.Provider) *providerView {
	p = p.For(purpose)
	v := &providerView{Purpose: purpose, Provider: p, Info: presentationFor(purpose, p), Endpoint: p.DefaultEndpoint, Model: p.DefaultModel, Suggestions: p.Suggestions}
	if p.Credential != "" {
		k := s.keyState(purpose, library.EmbeddingsConfig{APIKeyRef: p.Credential})
		v.HasKey, v.KeyHint = k.Saved, k.Hint
	}
	v.CanList = p.CanList
	return v
}

// keyState dice qué clave hay para la configuración c de purpose.
func (s *server) keyState(purpose library.Purpose, c library.EmbeddingsConfig) library.KeyState {
	if purpose == library.ForLibrarian {
		return s.lib.LibrarianKey(library.LibrarianConfig{APIKeyRef: c.APIKeyRef, APIKeyEnv: c.APIKeyEnv}, "")
	}
	return s.lib.EmbeddingsKey(c, "")
}

// Privacy es el aviso de que el Bibliotecario mandará Documentos fuera del
// equipo; vacío si la dirección es del propio equipo o no hay Proveedor.
func (v *providerView) Privacy() string {
	const sent = "se le enviarán trozos de tus Documentos junto con cada pregunta."
	if !v.Librarian() || v.Provider.Adapter == "none" {
		return ""
	}
	endpoint := v.Endpoint
	if endpoint == "" {
		endpoint = v.Provider.DefaultEndpoint
	}
	switch {
	case endpoint == "" && v.Provider.AsksEndpoint:
		return "Si la dirección no es de tu equipo, " + sent
	case onThisComputer(endpoint):
		return ""
	}
	return "Este Proveedor no está en tu equipo: " + sent
}

// onThisComputer dice si la dirección es del propio equipo. Lo que no se sabe
// leer no lo es.
func onThisComputer(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil {
		return false
	}
	host := u.Hostname()
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && (ip.IsLoopback() || ip.IsUnspecified())
}

// providerForm es lo que el usuario envió.
type providerForm struct {
	view *providerView
	cfg  library.EmbeddingsConfig
	key  string // clave recién escrita (vacía: se conserva la guardada)
}

// readEmbeddings lee el formulario y construye la configuración. Si el
// Proveedor no está en el catálogo, devuelve ok = false con el error en la vista.
func (s *server) readEmbeddings(r *http.Request) (providerForm, bool) {
	return s.readProvider(r, library.ForEmbeddings)
}

// readProvider lee el formulario de Proveedor de purpose. f.cfg tiene la forma
// común de las dos secciones (ver librarianConfig).
func (s *server) readProvider(r *http.Request, purpose library.Purpose) (f providerForm, ok bool) {
	p, found := library.Lookup(r.PostFormValue("provider"))
	found = found && p.Serves(purpose)
	if !found {
		p = library.Providers()[0]
	}
	f.view = s.newProviderView(purpose, p)
	f.view.Errors = map[string]*fieldErr{}
	if !found {
		f.view.Errors["provider"] = &fieldErr{"provider", "unknown", "La opción elegida no es válida."}
		return f, false
	}
	f.view.Model = strings.TrimSpace(r.PostFormValue("model"))
	if f.view.Model == otherModel {
		f.view.Model = strings.TrimSpace(r.PostFormValue("model_other"))
	}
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
			f.cfg.APIKeyRef = f.view.Provider.Credential
		}
	}
	return f, true
}

// providerMessage devuelve el texto en castellano de un error de la
// validación, según su campo y su código.
func providerMessage(ee *library.EmbeddingsError) string {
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
func (s *server) validate(f *providerForm, withKey bool) bool {
	v := f.view
	err := s.lib.ValidateProvider(v.Provider.ID, f.cfg, f.key)
	return setFieldErrors(v, err, withKey)
}

// setFieldErrors deja en v los errores de campo que contiene err y dice si no
// había ninguno.
func setFieldErrors(v *providerView, err error, withKey bool) bool {
	for _, ee := range library.EmbeddingsErrors(err) {
		if ee.Field == "key" && !withKey {
			continue
		}
		if _, dup := v.Errors[ee.Field]; !dup {
			v.Errors[ee.Field] = &fieldErr{ee.Field, ee.Code, providerMessage(ee)}
		}
	}
	return len(v.Errors) == 0
}

func (s *server) embeddingsSave(w http.ResponseWriter, r *http.Request) {
	s.saveProvider(w, r, library.ForEmbeddings)
}

func (s *server) librarianSave(w http.ResponseWriter, r *http.Request) {
	s.saveProvider(w, r, library.ForLibrarian)
}

// librarianConfig es la sección librarian con los campos comunes de c.
func librarianConfig(c library.EmbeddingsConfig) library.LibrarianConfig {
	return library.LibrarianConfig{Provider: c.Provider, Model: c.Model, Endpoint: c.Endpoint, APIKeyEnv: c.APIKeyEnv, APIKeyRef: c.APIKeyRef}
}

// saveProvider guarda el formulario de Proveedor de purpose, sin tocar la otra
// sección.
func (s *server) saveProvider(w http.ResponseWriter, r *http.Request, purpose library.Purpose) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulario no válido", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	welcome := isWelcome(r)
	f, ok := s.readProvider(r, purpose)
	f.view.Welcome = welcome
	if !ok {
		cat := s.catalogView(r, purpose, welcome)
		cat.Error = f.view.Errors["provider"]
		s.renderProviders(w, r, http.StatusUnprocessableEntity, cat)
		return
	}
	cfg := s.lib.Config()
	if purpose == library.ForLibrarian {
		cfg.Librarian = librarianConfig(f.cfg)
	} else {
		cfg.Embeddings = f.cfg
	}
	_, err := s.lib.Apply(context.WithoutCancel(r.Context()), cfg, library.ApplyOptions{
		ConfigPath: s.configFile.Path, Purpose: purpose, ProviderID: f.view.Provider.ID,
		CredentialName: f.view.Provider.Credential, CredentialValue: f.key,
	})
	if len(library.EmbeddingsErrors(err)) > 0 {
		setFieldErrors(f.view, err, true) // la validación de Apply, la única
		s.renderProvider(w, r, http.StatusUnprocessableEntity, f.view)
		return
	}
	if err != nil {
		log.Printf("web: apply %s: %v", purpose, err)
		f.view.Errors["provider"] = &fieldErr{"provider", "apply", applyFailure(err)}
		s.renderProvider(w, r, http.StatusUnprocessableEntity, f.view)
		return
	}
	v := s.viewFromConfig(purpose, f.cfg)
	v.Saved, v.Welcome = true, welcome
	if purpose == library.ForEmbeddings {
		v.Progress = s.progress(r)
	}
	w.Header().Set("HX-Trigger", statusRefreshEvent)
	s.renderProvider(w, r, http.StatusOK, v)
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

// checkView es el resultado de «Comprobar»: el aviso y el paso «Modelo» ya
// rehecho con la lista (o con las sugerencias si falló).
type checkView struct {
	Kind, Message string
	Detail        *providerView
}

// embeddingsCheck comprueba que el Proveedor responde listando sus modelos.
// Nunca muestra el texto del error: la causa y la ayuda salen del catálogo.
func (s *server) embeddingsCheck(w http.ResponseWriter, r *http.Request) {
	s.checkProvider(w, r, library.ForEmbeddings)
}

func (s *server) librarianCheck(w http.ResponseWriter, r *http.Request) {
	s.checkProvider(w, r, library.ForLibrarian)
}

func (s *server) checkProvider(w http.ResponseWriter, r *http.Request, purpose library.Purpose) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulario no válido", http.StatusBadRequest)
		return
	}
	f, ok := s.readProvider(r, purpose)
	v := f.view
	if v.Model == "" {
		v.Model = v.Provider.DefaultModel
	}
	if !ok || !v.Provider.CanList {
		s.renderPartial(w, "embedding-check", checkView{Kind: "warn", Message: "Este Proveedor no ofrece la lista de modelos; elige uno de los sugeridos o escribe el nombre a mano.", Detail: v})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), probeTimeout)
	defer cancel()
	list := s.lib.EmbeddingModels
	if purpose == library.ForLibrarian {
		list = func(ctx context.Context, c library.EmbeddingsConfig, key string) ([]string, error) {
			return s.lib.LibrarianModels(ctx, librarianConfig(c), key)
		}
	}
	models, err := list(ctx, f.cfg, f.key)
	if err != nil {
		s.renderPartial(w, "embedding-check", checkView{Kind: "warn", Message: describeProbeError(err, f), Detail: v})
		return
	}
	for i, m := range models {
		if v.Provider.SameModel(m, v.Model) {
			// El elegido conserva su nombre: guardar otro recalcularía los vectores.
			models[i] = v.Model
		}
	}
	v.Listed, v.Models = true, models
	s.renderPartial(w, "embedding-check", checkView{Kind: "ok", Message: "El Proveedor responde.", Detail: v})
}

// fieldOrder es el orden de los campos del formulario, para mostrar siempre el
// mismo error cuando hay varios.
var fieldOrder = []string{"provider", "endpoint", "model", "key"}

// probeForm lee el formulario de una prueba y, si no sirve, responde con tmpl y
// el primer error. Probar la conexión valida los campos (validate); listar
// modelos no los necesita.
func (s *server) probeForm(w http.ResponseWriter, r *http.Request, tmpl string, validate bool) (providerForm, bool) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulario no válido", http.StatusBadRequest)
		return providerForm{}, false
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
		if p.Program {
			head = "No has iniciado sesión o tu cuenta no tiene acceso."
		}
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
func describeProbeError(err error, f providerForm) string {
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
