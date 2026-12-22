package provider

import (
	"errors"

	"github.com/dduyn/sparck/internal/config"
)

// Fuentes de la clave de un Proveedor.
const (
	KeyFromEnv   = "env"   // variable de entorno de api_key_env, con valor
	KeyFromTyped = "typed" // clave recién escrita, aún sin guardar
	KeyFromSaved = "saved" // secreto api_key_ref de credentials.json
	KeyNone      = "none"
)

// Request es la configuración de un Proveedor tal como la escribe la persona,
// sirva para lo que sirva.
type Request struct {
	Section  string // ver Settings.Section
	Adapter  string
	Endpoint string
	Model    string
	KeyEnv   string // api_key_env
	KeyRef   string // api_key_ref
	TypedKey string // clave recién escrita, aún sin guardar
}

// Keys es de donde salen las claves: el entorno y credentials.json.
type Keys struct {
	CredentialsPath string
	Getenv          func(string) string
}

// Key aplica la prioridad de la clave, la única regla: la variable de entorno de
// api_key_env, la recién escrita (que ocupa el lugar de api_key_ref) y el
// secreto api_key_ref de credentials.json.
func (k Keys) Key(r Request) (source, key string, err error) {
	var fromEnv string
	if r.KeyEnv != "" {
		fromEnv = k.Getenv(r.KeyEnv) // una sola lectura por resolución
	}
	switch {
	case fromEnv != "":
		return KeyFromEnv, fromEnv, nil
	case r.TypedKey != "":
		return KeyFromTyped, r.TypedKey, nil
	case r.KeyRef != "":
		creds, err := config.LoadCredentials(k.CredentialsPath)
		if err != nil {
			return KeyNone, "", err
		}
		key, ok := creds[r.KeyRef]
		if !ok || key == "" {
			return KeyNone, "", NewKeyNotSaved(r.Section, r.KeyRef, " in "+k.CredentialsPath)
		}
		return KeyFromSaved, key, nil
	}
	return KeyNone, "", nil
}

// Settings convierte r en los ajustes de un adaptador, resolviendo la clave con
// Key: la única resolución. keyErr es el fallo de la clave (una Credencial no
// guardada o credentials.json ilegible), aparte de las reglas del Proveedor.
func (k Keys) Settings(r Request) (s Settings, keyErr error) {
	s = Settings{Section: r.Section, Adapter: r.Adapter, Endpoint: r.Endpoint, Model: r.Model, KeyEnv: r.KeyEnv}
	_, s.APIKey, keyErr = k.Key(r)
	return s, keyErr
}

// Validate resuelve r y la valida contra el Proveedor id del catálogo (vacío: el
// que se deduce de su Adaptador y su endpoint): la única validación completa,
// reglas del catálogo y clave. Los fallos son *FieldError, todos a la vez.
func (k Keys) Validate(id string, r Request) (Settings, error) {
	s, keyErr := k.Settings(r)
	var p Provider
	if id != "" {
		var ok bool
		if p, ok = Lookup(id); !ok {
			return s, UnknownProvider(r.Section, id)
		}
	} else {
		var err error
		if p, err = Resolve(s); err != nil {
			return s, err
		}
	}
	if p.Adapter == "none" {
		return s, nil
	}
	if keyErr != nil {
		if _, ok := keyErr.(*FieldError); !ok {
			return s, keyErr
		}
	}
	err := Validate(p, s)
	if keyErr == nil {
		return s, err
	}
	// Una Credencial que no está guardada sustituye al fallo genérico de la clave.
	errs := []error{}
	for _, fe := range FieldErrors(err) {
		if fe.Field != FieldKey {
			errs = append(errs, fe)
		}
	}
	return s, errors.Join(append(errs, keyErr)...)
}
