package embedding

import (
	"bytes"
	_ "embed"
	"encoding/json"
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
// formulario de Ajustes, Open, Reconfigure y Apply comparten. Se leen de
// providers.json.
type Provider struct {
	ID              string `json:"id"`               // "none", "openai", "ollama", "other"…: el valor del campo provider del formulario
	Adapter         string `json:"adapter"`          // protocolo con el que se habla con él ("none", "ollama" u "openai")
	DefaultEndpoint string `json:"default_endpoint"` // endpoint por defecto; vacío si no tiene
	// Fallback hace que el Proveedor recoja los endpoints de su Adaptador que
	// ningún otro Proveedor reclama (Ollama en otra máquina, un servidor
	// compatible con OpenAI cualquiera).
	Fallback         bool     `json:"fallback"`
	AsksEndpoint     bool     `json:"asks_endpoint"`     // el formulario pide el endpoint
	EndpointRequired bool     `json:"endpoint_required"` // sin endpoint no se puede abrir
	AsksKey          bool     `json:"asks_key"`          // el formulario pide la clave
	KeyRequired      bool     `json:"key_required"`      // sin clave no se puede abrir
	CanList          bool     `json:"can_list"`          // sabe listar sus modelos
	Credential       string   `json:"credential"`
	DefaultModel     string   `json:"default_model"`
	Suggestions      []string `json:"suggestions"`
	// Help es la ayuda accionable de cada causa de fallo, en castellano. {model}
	// se sustituye por el modelo configurado.
	Help map[Cause]string `json:"help"`
}

// HelpFor devuelve la ayuda de este Proveedor para cause, con model puesto; vacía
// si el catálogo no tiene ayuda para esa causa.
func (p Provider) HelpFor(cause Cause, model string) string {
	return strings.ReplaceAll(p.Help[cause], "{model}", model)
}

// SameModel dice si a y b nombran el mismo modelo en este Proveedor. En Ollama un
// nombre sin etiqueta equivale a «:latest», que es como los lista.
func (p Provider) SameModel(a, b string) bool {
	if p.Adapter == "ollama" {
		a, b = strings.TrimSuffix(a, ":latest"), strings.TrimSuffix(b, ":latest")
	}
	return a == b
}

//go:embed providers.json
var catalogJSON []byte

// Catalog es la única fuente de las reglas de los Proveedores, leída de
// providers.json. Añadir uno es añadir su entrada allí (más un Adaptador, si
// hace falta uno nuevo, y su presentación en la web). Un providers.json mal
// formado detiene el arranque: está embebido, así que es un error de build.
var Catalog = mustParseCatalog(catalogJSON)

func mustParseCatalog(data []byte) []Provider {
	c, err := ParseCatalog(data)
	if err != nil {
		panic(err)
	}
	return c
}

// ParseCatalog lee un catálogo de Proveedores en JSON. Rechaza campos
// desconocidos, ids vacíos o repetidos, Adaptadores vacíos y causas de fallo
// que no existen.
func ParseCatalog(data []byte) ([]Provider, error) {
	var out []Provider
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		return nil, fmt.Errorf("embedding catalog: %w", err)
	}
	seen := map[string]bool{}
	for i, p := range out {
		switch {
		case p.ID == "":
			return nil, fmt.Errorf("embedding catalog: entry %d has no id", i)
		case p.Adapter == "":
			return nil, fmt.Errorf("embedding catalog: provider %q has no adapter", p.ID)
		case seen[p.ID]:
			return nil, fmt.Errorf("embedding catalog: duplicate id %q", p.ID)
		}
		seen[p.ID] = true
		for c := range p.Help {
			switch c {
			case CauseUnreachable, CauseUnauthorized, CauseModelNotFound, CauseOther:
			default:
				return nil, fmt.Errorf("embedding catalog: provider %q has help for unknown cause %q", p.ID, c)
			}
		}
	}
	return out, nil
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
