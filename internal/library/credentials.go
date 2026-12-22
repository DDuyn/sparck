package library

import (
	"context"
	"errors"
	"fmt"

	"github.com/dduyn/sparck/internal/config"
	"github.com/dduyn/sparck/internal/embedding"
	"github.com/dduyn/sparck/internal/provider"
)

// credentialsPath es el archivo de secretos: el de WithCredentialsFile o
// credentials.json en la carpeta de usuario. Vacío si no se puede determinar.
func credentialsPath(o options) string {
	if o.credsPath != "" {
		return o.credsPath
	}
	p, _ := config.DefaultCredentialsPath()
	return p
}

// embeddingsSection encabeza los errores de la configuración de embeddings.
const embeddingsSection = "embeddings"

// Fuentes de la clave de un Proveedor (KeyState.Source).
const (
	KeyFromEnv   = "env"   // variable de entorno de api_key_env, con valor
	KeyFromTyped = "typed" // clave recién escrita, aún sin guardar
	KeyFromSaved = "saved" // secreto api_key_ref de credentials.json
	KeyNone      = "none"
)

// resolveKey aplica la prioridad de la clave, la única regla: la variable de
// entorno de api_key_env, typed (una clave recién escrita, aún sin guardar, que
// ocupa el lugar de api_key_ref) y el secreto api_key_ref de credentials.json.
func resolveKey(c EmbeddingsConfig, typed, credsPath string, getenv func(string) string) (source, key string, err error) {
	var fromEnv string
	if c.APIKeyEnv != "" {
		fromEnv = getenv(c.APIKeyEnv) // una sola lectura por resolución
	}
	switch {
	case fromEnv != "":
		return KeyFromEnv, fromEnv, nil
	case typed != "":
		return KeyFromTyped, typed, nil
	case c.APIKeyRef != "":
		creds, err := config.LoadCredentials(credsPath)
		if err != nil {
			return KeyNone, "", err
		}
		key, ok := creds[c.APIKeyRef]
		if !ok || key == "" {
			return KeyNone, "", provider.NewKeyNotSaved(embeddingsSection, c.APIKeyRef, " in "+credsPath)
		}
		return KeyFromSaved, key, nil
	}
	return KeyNone, "", nil
}

// resolveSettings convierte la configuración de embeddings en los ajustes de
// un adaptador, resolviendo la clave con resolveKey: la única resolución. keyErr
// es el fallo de la clave (una Credencial no guardada o credentials.json
// ilegible), aparte de las reglas del Proveedor.
func resolveSettings(c EmbeddingsConfig, typed, credsPath string, getenv func(string) string) (s provider.Settings, keyErr error) {
	s = provider.Settings{Section: embeddingsSection, Adapter: c.Provider, Endpoint: c.Endpoint, Model: c.Model, KeyEnv: c.APIKeyEnv}
	_, s.APIKey, keyErr = resolveKey(c, typed, credsPath, getenv)
	return s, keyErr
}

// resolveEmbeddings resuelve c y la valida contra el Proveedor id del catálogo
// (vacío: el que se deduce de su Adaptador y su endpoint): la única validación,
// la misma para el formulario, Open, Reconfigure y Apply. Los fallos son
// *EmbeddingsError, todos a la vez.
func resolveEmbeddings(id string, c EmbeddingsConfig, typed, credsPath string, getenv func(string) string) (provider.Settings, error) {
	s, keyErr := resolveSettings(c, typed, credsPath, getenv)
	var p provider.Provider
	if id != "" {
		var ok bool
		if p, ok = provider.Lookup(id); !ok {
			return s, provider.UnknownProvider(embeddingsSection, id)
		}
	} else {
		var err error
		if p, err = provider.Resolve(s); err != nil {
			return s, err
		}
	}
	if p.Adapter == "none" {
		return s, nil
	}
	if keyErr != nil {
		if _, ok := keyErr.(*provider.FieldError); !ok {
			return s, keyErr
		}
	}
	err := provider.Validate(p, s)
	if keyErr == nil {
		return s, err
	}
	// Una Credencial que no está guardada sustituye al fallo genérico de la clave.
	errs := []error{}
	for _, fe := range provider.FieldErrors(err) {
		if fe.Field != provider.FieldKey {
			errs = append(errs, fe)
		}
	}
	return s, errors.Join(append(errs, keyErr)...)
}

// KeyState describe la clave de un Proveedor sin exponerla.
type KeyState struct {
	Source string // KeyFromEnv, KeyFromTyped, KeyFromSaved o KeyNone
	Saved  bool   // hay un secreto guardado con el api_key_ref de la configuración
	Hint   string // últimos caracteres del secreto guardado; vacío si no hay o es corto
}

// EmbeddingsKey dice de dónde saldría la clave de c y qué hay guardado con su
// api_key_ref, para que la interfaz lo muestre. typed es una clave recién
// escrita, aún sin guardar.
func (l *Library) EmbeddingsKey(c EmbeddingsConfig, typed string) KeyState {
	st := KeyState{Source: KeyNone}
	if source, _, err := resolveKey(c, typed, l.credsPath, l.getenv); err == nil {
		st.Source = source
	}
	if c.APIKeyRef != "" {
		st.Saved = l.HasCredential(c.APIKeyRef)
		st.Hint = l.CredentialHint(c.APIKeyRef)
	}
	return st
}

// SaveCredential guarda la clave name en credentials.json (permisos 0600,
// escritura atómica). El YAML la referencia por nombre con api_key_ref. El
// Proveedor la usa en el siguiente Reconfigure: la clave efectiva cambió.
func (l *Library) SaveCredential(name, value string) error {
	if name == "" || value == "" {
		return fmt.Errorf("credentials: name and value are required")
	}
	if l.credsPath == "" {
		return fmt.Errorf("credentials: no user config directory available")
	}
	return config.SaveCredential(l.credsPath, name, value)
}

// CredentialHint devuelve los últimos caracteres de la clave guardada con ese
// nombre, que es lo único que se puede mostrar de ella; vacío si no hay clave
// (o es demasiado corta para mostrar nada).
func (l *Library) CredentialHint(name string) string {
	creds, err := config.LoadCredentials(l.credsPath)
	if err != nil {
		return ""
	}
	return config.Hint(creds[name])
}

// Causas de un fallo de TestEmbeddings o EmbeddingModels; se reconocen con
// errors.Is.
var (
	ErrUnreachable   = provider.ErrUnreachable
	ErrUnauthorized  = provider.ErrUnauthorized
	ErrModelNotFound = provider.ErrModelNotFound
	ErrNoModelList   = provider.ErrNoModelList
)

// Cause es la causa clasificada de un fallo del Proveedor (ver provider.Cause).
type Cause = provider.Cause

const (
	CauseUnreachable   = provider.CauseUnreachable
	CauseUnauthorized  = provider.CauseUnauthorized
	CauseModelNotFound = provider.CauseModelNotFound
	CauseOther         = provider.CauseOther
)

// ClassifyError clasifica el error de TestEmbeddings o EmbeddingsModels.
func ClassifyError(err error) Cause { return provider.Classify(err) }

// Endpoints por defecto de los Proveedores; viven en el adaptador.
const (
	OllamaEndpoint = provider.OllamaEndpoint
)

// Provider es una entrada del catálogo de Proveedores (ver provider.Catalog).
type Provider = provider.Provider

// Lookup devuelve el Proveedor del catálogo con ese id.
func Lookup(id string) (Provider, bool) { return provider.Lookup(id) }

// Providers devuelve el catálogo de Proveedores, en el orden en que se ofrecen.
func Providers() []Provider { return append([]Provider(nil), provider.Catalog...) }

// ProviderOf deduce el Proveedor de c a partir de su Adaptador y su endpoint.
// Con un Adaptador desconocido devuelve el Proveedor vacío.
func ProviderOf(c EmbeddingsConfig) Provider {
	p, _ := provider.ProviderOf(c.Provider, c.Endpoint)
	return p
}

// CanListModels indica si el Proveedor de c sabe listar sus modelos; si no, la
// interfaz no debe ofrecer el control.
func CanListModels(c EmbeddingsConfig) bool {
	return provider.CanListModels(provider.Settings{Adapter: c.Provider, Endpoint: c.Endpoint})
}

// TestEmbeddings comprueba la conexión con el Proveedor de c embebiendo un texto
// corto, sin tocar la configuración vigente. key es una clave recién escrita
// que aún no se ha guardado; vacía, se usa la de api_key_env o api_key_ref.
func (l *Library) TestEmbeddings(ctx context.Context, c EmbeddingsConfig, key string) error {
	s, err := resolveEmbeddings("", c, key, l.credsPath, l.getenv)
	if err != nil {
		return err
	}
	return embedding.Check(ctx, s)
}

// EmbeddingModels lista los modelos del Proveedor de c (ErrNoModelList si no los
// ofrece). key funciona como en TestEmbeddings.
func (l *Library) EmbeddingModels(ctx context.Context, c EmbeddingsConfig, key string) ([]string, error) {
	s, keyErr := resolveSettings(c, key, l.credsPath, l.getenv)
	if keyErr != nil {
		return nil, keyErr
	}
	return provider.Models(ctx, s)
}

// HasCredential indica si hay una clave guardada con ese nombre.
func (l *Library) HasCredential(name string) bool {
	creds, err := config.LoadCredentials(l.credsPath)
	return err == nil && creds[name] != ""
}
