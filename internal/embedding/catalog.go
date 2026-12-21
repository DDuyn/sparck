package embedding

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Cause es la causa clasificada de un fallo del Proveedor: un conjunto cerrado.
// Es lo único del error que sale de la biblioteca (el texto puede traer una
// clave).
type Cause string

const (
	CauseUnreachable   Cause = "unreachable"     // sin conexión
	CauseUnauthorized  Cause = "unauthorized"    // clave rechazada
	CauseModelNotFound Cause = "model-not-found" // modelo inexistente
	CauseOther         Cause = "other"           // cualquier otro error
)

// Classify clasifica err; nil no tiene causa.
func Classify(err error) Cause {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrUnreachable):
		return CauseUnreachable
	case errors.Is(err, ErrUnauthorized):
		return CauseUnauthorized
	case errors.Is(err, ErrModelNotFound):
		return CauseModelNotFound
	}
	return CauseOther
}

// Provider es una entrada del catálogo: las reglas de un Proveedor que el
// formulario de Ajustes, Open, Reconfigure y Apply comparten.
type Provider struct {
	ID              string // "none", "openai", "ollama", "other"…: el valor del campo provider del formulario
	Adapter         string // protocolo con el que se habla con él ("none", "ollama" u "openai")
	DefaultEndpoint string // endpoint por defecto; vacío si no tiene
	// Fallback hace que el Proveedor recoja los endpoints de su Adaptador que
	// ningún otro Proveedor reclama (Ollama en otra máquina, un servidor
	// compatible con OpenAI cualquiera).
	Fallback         bool
	AsksEndpoint     bool // el formulario pide el endpoint
	EndpointRequired bool // sin endpoint no se puede abrir
	AsksKey          bool // el formulario pide la clave
	KeyRequired      bool // sin clave no se puede abrir
	CanList          bool // sabe listar sus modelos
	Credential       string
	DefaultModel     string
	Suggestions      []string
	// Help es la ayuda accionable de cada causa de fallo, en castellano. {model}
	// se sustituye por el modelo configurado.
	Help map[Cause]string
}

// HelpFor devuelve la ayuda de este Proveedor para cause, con model puesto; vacía
// si el catálogo no tiene ayuda para esa causa.
func (p Provider) HelpFor(cause Cause, model string) string {
	return strings.ReplaceAll(p.Help[cause], "{model}", model)
}

// Catalog es la única fuente de las reglas de los Proveedores. Añadir uno es
// añadir una entrada (más un Adaptador, si hace falta uno nuevo, y su fila de
// presentación en la web).
var Catalog = []Provider{
	{ID: "none", Adapter: "none"},
	{ID: "openai", Adapter: "openai", DefaultEndpoint: OpenAIEndpoint, AsksKey: true, KeyRequired: true, CanList: true,
		Credential: "openai", DefaultModel: "text-embedding-3-small",
		Help: map[Cause]string{
			CauseUnreachable:   "Comprueba tu conexión a internet.",
			CauseUnauthorized:  "Revisa la clave de OpenAI y su caducidad.",
			CauseModelNotFound: "Revisa el nombre del modelo en la documentación de OpenAI.",
			CauseOther:         "El detalle está en el registro de Sparck.",
		}},
	{ID: "ollama", Adapter: "ollama", DefaultEndpoint: OllamaEndpoint, Fallback: true, AsksEndpoint: true, CanList: true,
		DefaultModel: "nomic-embed-text",
		Help: map[Cause]string{
			CauseUnreachable:   "Ollama no responde: instálalo y arráncalo desde ollama.com, o revisa la dirección si está en otra máquina.",
			CauseUnauthorized:  "Si tu servidor de Ollama exige clave, revísala y su caducidad.",
			CauseModelNotFound: "Ollama no tiene ese modelo: descárgalo con «ollama pull {model}».",
			CauseOther:         "El detalle está en el registro de Sparck.",
		}},
	{ID: "other", Adapter: "openai", Fallback: true, AsksEndpoint: true, EndpointRequired: true, AsksKey: true, CanList: true,
		Credential: "openai-compatible",
		Help: map[Cause]string{
			CauseUnreachable:   "Revisa la dirección del servidor y que esté en marcha.",
			CauseUnauthorized:  "Revisa la clave y su caducidad.",
			CauseModelNotFound: "Revisa el nombre del modelo y, si es correcto, revisa la dirección: puede que no sea la de su API.",
			CauseOther:         "El detalle está en el registro de Sparck.",
		}},
}

// Lookup devuelve el Proveedor del catálogo con ese id.
func Lookup(id string) (Provider, bool) {
	for _, p := range Catalog {
		if p.ID == id {
			return p, true
		}
	}
	return Provider{}, false
}

// ProviderOf deduce el Proveedor de una configuración a partir de su Adaptador
// y su endpoint: el único sitio donde se hace. Un Adaptador desconocido no
// tiene Proveedor (ok = false).
func ProviderOf(adapter, endpoint string) (Provider, bool) {
	if adapter == "" {
		adapter = "none"
	}
	var fallback *Provider
	var named *Provider
	host := hostOf(endpoint)
	for i := range Catalog {
		p := &Catalog[i]
		if p.Adapter != adapter {
			continue
		}
		switch {
		case p.Fallback:
			if fallback == nil {
				fallback = p
			}
		case named == nil && (endpoint == "" || (host != "" && host == hostOf(p.DefaultEndpoint))):
			named = p
		}
	}
	switch {
	case named != nil:
		return *named, true
	case fallback != nil:
		return *fallback, true
	}
	return Provider{}, false
}

func hostOf(endpoint string) string {
	u, err := url.Parse(endpoint)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// ConfigEndpoint es el endpoint que se guarda en el YAML cuando la persona
// eligió p y escribió entered (solo si p pide el endpoint). Si coincide con el
// de por defecto del Adaptador se deja vacío, como siempre.
func (p Provider) ConfigEndpoint(entered string) string {
	if p.AsksEndpoint {
		return entered
	}
	switch {
	case p.DefaultEndpoint == "", p.Adapter == "openai" && p.DefaultEndpoint == OpenAIEndpoint,
		p.Adapter == "ollama" && p.DefaultEndpoint == OllamaEndpoint:
		return ""
	}
	return p.DefaultEndpoint
}

// Códigos de FieldError.Code y campos de FieldError.Field: un conjunto cerrado.
const (
	FieldProvider = "provider"
	FieldEndpoint = "endpoint"
	FieldModel    = "model"
	FieldKey      = "key"

	CodeRequired = "required"
	CodeUnknown  = "unknown"
	CodeEnvEmpty = "env-empty"
	CodeNotSaved = "not-saved"
)

// FieldError es una configuración de embeddings inutilizable, asociada al
// campo del formulario que la causa.
type FieldError struct {
	Field string // FieldProvider, FieldEndpoint, FieldModel o FieldKey
	Code  string // CodeRequired, CodeUnknown, CodeEnvEmpty o CodeNotSaved
	Env   string // nombre de la variable de entorno, si interviene
	msg   string
}

func (e *FieldError) Error() string { return e.msg }

// UnknownProvider es el error de un Proveedor (o Adaptador) que no existe.
func UnknownProvider(id string) *FieldError {
	return &FieldError{Field: FieldProvider, Code: CodeUnknown, msg: fmt.Sprintf("embeddings: unknown provider %q", id)}
}

// NewKeyNotSaved es el error de una Credencial (api_key_ref) que no está guardada.
func NewKeyNotSaved(ref, where string) *FieldError {
	return &FieldError{Field: FieldKey, Code: CodeNotSaved, msg: fmt.Sprintf("embeddings: credential %q (api_key_ref) is not saved%s", ref, where)}
}

// Validate comprueba, sin tocar nada, que s se puede abrir con el Proveedor p:
// la única validación, para el formulario, Open, Reconfigure y Apply. Devuelve
// todos los fallos (un *FieldError por campo, en el orden del formulario)
// unidos con errors.Join.
func Validate(p Provider, s Settings) error {
	if p.Adapter == "none" {
		return nil
	}
	var errs []error
	fail := func(field, code, env, format string, args ...any) {
		errs = append(errs, &FieldError{Field: field, Code: code, Env: env, msg: fmt.Sprintf(format, args...)})
	}
	if p.Adapter != "ollama" && p.Adapter != "openai" {
		return UnknownProvider(p.Adapter)
	}
	if p.EndpointRequired && s.Endpoint == "" {
		fail(FieldEndpoint, CodeRequired, "", "embeddings: this provider needs an endpoint")
	}
	if s.Model == "" {
		fail(FieldModel, CodeRequired, "", "embeddings: model is required")
	}
	if s.APIKey == "" {
		switch {
		case s.KeyEnv != "":
			fail(FieldKey, CodeEnvEmpty, s.KeyEnv, "embeddings: environment variable %s (api_key_env) is empty or unset", s.KeyEnv)
		case p.KeyRequired:
			fail(FieldKey, CodeRequired, "", "embeddings: provider %s needs a key (api_key_env or api_key_ref)", p.ID)
		}
	}
	return errors.Join(errs...)
}

// FieldErrors devuelve los *FieldError que contiene err, en orden.
func FieldErrors(err error) []*FieldError {
	var out []*FieldError
	var walk func(error)
	walk = func(e error) {
		switch e := e.(type) {
		case nil:
		case *FieldError:
			out = append(out, e)
		case interface{ Unwrap() []error }:
			for _, c := range e.Unwrap() {
				walk(c)
			}
		case interface{ Unwrap() error }:
			walk(e.Unwrap())
		}
	}
	walk(err)
	return out
}
