package provider

import (
	"errors"
	"fmt"
)

// Settings es lo que hace falta de la configuración para elegir un Proveedor.
type Settings struct {
	Section  string // sección de la configuración que los usa ("embeddings" o "librarian", como su Purpose): encabeza los errores
	Adapter  string // "none" (o vacío): sin Proveedor
	Endpoint string // URL base; vacío = la de por defecto del Adaptador
	Model    string
	APIKey   string // clave ya resuelta (ver Keys.Key)
	KeyEnv   string // nombre de api_key_env (solo para los mensajes de error)
}

// Resolve deduce el Proveedor de s. Un Adaptador desconocido devuelve un
// *FieldError sobre el campo provider.
func Resolve(s Settings) (Provider, error) {
	p, ok := ProviderOf(s.Adapter, s.Endpoint)
	if !ok {
		return Provider{}, UnknownProvider(s.Section, s.Adapter)
	}
	return p, nil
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

// FieldError es una configuración de Proveedor inutilizable, asociada al
// campo del formulario que la causa.
type FieldError struct {
	Field string // FieldProvider, FieldEndpoint, FieldModel o FieldKey
	Code  string // CodeRequired, CodeUnknown, CodeEnvEmpty o CodeNotSaved
	Env   string // nombre de la variable de entorno, si interviene
	msg   string
}

func (e *FieldError) Error() string { return e.msg }

// UnknownProvider es el error de un Proveedor (o Adaptador) que no existe.
func UnknownProvider(section, id string) *FieldError {
	return &FieldError{Field: FieldProvider, Code: CodeUnknown, msg: fmt.Sprintf("%s: unknown provider %q", section, id)}
}

// NewKeyNotSaved es el error de una Credencial (api_key_ref) que no está guardada.
func NewKeyNotSaved(section, ref, where string) *FieldError {
	return &FieldError{Field: FieldKey, Code: CodeNotSaved, msg: fmt.Sprintf("%s: credential %q (api_key_ref) is not saved%s", section, ref, where)}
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
		errs = append(errs, &FieldError{Field: field, Code: code, Env: env, msg: s.Section + ": " + fmt.Sprintf(format, args...)})
	}
	switch p.Adapter {
	case "ollama", "openai", "copilot":
	default:
		return UnknownProvider(s.Section, p.Adapter)
	}
	if !p.Serves(Purpose(s.Section)) {
		return UnknownProvider(s.Section, p.ID)
	}
	if p.EndpointRequired && s.Endpoint == "" {
		fail(FieldEndpoint, CodeRequired, "", "this provider needs an endpoint")
	}
	if s.Model == "" {
		fail(FieldModel, CodeRequired, "", "model is required")
	}
	if s.APIKey == "" {
		switch {
		case s.KeyEnv != "":
			fail(FieldKey, CodeEnvEmpty, s.KeyEnv, "environment variable %s (api_key_env) is empty or unset", s.KeyEnv)
		case p.KeyRequired:
			fail(FieldKey, CodeRequired, "", "provider %s needs a key (api_key_env or api_key_ref)", p.ID)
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
