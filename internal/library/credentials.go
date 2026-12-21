package library

import (
	"context"
	"fmt"
	"os"

	"github.com/dduyn/sparck/internal/config"
	"github.com/dduyn/sparck/internal/embedding"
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
func resolveKey(c EmbeddingsConfig, typed, credsPath string) (source, key string, err error) {
	switch {
	case c.APIKeyEnv != "" && os.Getenv(c.APIKeyEnv) != "":
		return KeyFromEnv, os.Getenv(c.APIKeyEnv), nil
	case typed != "":
		return KeyFromTyped, typed, nil
	case c.APIKeyRef != "":
		creds, err := config.LoadCredentials(credsPath)
		if err != nil {
			return KeyNone, "", err
		}
		key, ok := creds[c.APIKeyRef]
		if !ok || key == "" {
			return KeyNone, "", fmt.Errorf("embeddings: credential %q (api_key_ref) is not saved in %s", c.APIKeyRef, credsPath)
		}
		return KeyFromSaved, key, nil
	}
	return KeyNone, "", nil
}

// embeddingSettings convierte la configuración de embeddings en los ajustes de
// un adaptador, resolviendo la clave con resolveKey.
func embeddingSettings(c EmbeddingsConfig, typed, credsPath string) (embedding.Settings, error) {
	s := embedding.Settings{Provider: c.Provider, Endpoint: c.Endpoint, Model: c.Model}
	source, key, err := resolveKey(c, typed, credsPath)
	if err != nil {
		return s, err
	}
	if source == KeyNone {
		s.KeyEnv = c.APIKeyEnv // vacía o sin definir: el adaptador lo señala
	}
	s.APIKey = key
	return s, nil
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
	if source, _, err := resolveKey(c, typed, l.credsPath); err == nil {
		st.Source = source
	}
	if c.APIKeyRef != "" {
		st.Saved = l.HasCredential(c.APIKeyRef)
		st.Hint = l.CredentialHint(c.APIKeyRef)
	}
	return st
}

// SaveCredential guarda la clave name en credentials.json (permisos 0600,
// escritura atómica). El YAML la referencia por nombre con api_key_ref. Se
// aplica al Proveedor en el siguiente Reconfigure.
func (l *Library) SaveCredential(name, value string) error {
	if name == "" || value == "" {
		return fmt.Errorf("credentials: name and value are required")
	}
	if l.credsPath == "" {
		return fmt.Errorf("credentials: no user config directory available")
	}
	if err := config.SaveCredential(l.credsPath, name, value); err != nil {
		return err
	}
	l.engine.CredentialSaved()
	return nil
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
	ErrUnreachable   = embedding.ErrUnreachable
	ErrUnauthorized  = embedding.ErrUnauthorized
	ErrModelNotFound = embedding.ErrModelNotFound
	ErrNoModelList   = embedding.ErrNoModelList
)

// Endpoints por defecto de los Proveedores; viven en el adaptador.
const (
	GitHubModelsEndpoint = embedding.GitHubModelsEndpoint
	OllamaEndpoint       = embedding.OllamaEndpoint
)

// EmbeddingsFlavor deduce la variante del Proveedor de c: "none", "ollama",
// "openai", "github" u "other".
func EmbeddingsFlavor(c EmbeddingsConfig) string {
	return embedding.Flavor(c.Provider, c.Endpoint)
}

// CanListModels indica si el Proveedor de c sabe listar sus modelos; si no, la
// interfaz no debe ofrecer el control.
func CanListModels(c EmbeddingsConfig) bool {
	return embedding.CanListModels(embedding.Settings{Provider: c.Provider, Endpoint: c.Endpoint})
}

// TestEmbeddings comprueba la conexión con el Proveedor de c embebiendo un texto
// corto, sin tocar la configuración vigente. key es una clave recién escrita
// que aún no se ha guardado; vacía, se usa la de api_key_env o api_key_ref.
func (l *Library) TestEmbeddings(ctx context.Context, c EmbeddingsConfig, key string) error {
	s, err := embeddingSettings(c, key, l.credsPath)
	if err != nil {
		return err
	}
	return embedding.Check(ctx, s)
}

// EmbeddingModels lista los modelos del Proveedor de c (ErrNoModelList si no los
// ofrece). key funciona como en TestEmbeddings.
func (l *Library) EmbeddingModels(ctx context.Context, c EmbeddingsConfig, key string) ([]string, error) {
	s, err := embeddingSettings(c, key, l.credsPath)
	if err != nil {
		return nil, err
	}
	return embedding.Models(ctx, s)
}

// HasCredential indica si hay una clave guardada con ese nombre.
func (l *Library) HasCredential(name string) bool {
	creds, err := config.LoadCredentials(l.credsPath)
	return err == nil && creds[name] != ""
}
