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

// embeddingSettings convierte la configuración de embeddings en los ajustes de
// un adaptador, resolviendo la clave. Prioridad: la variable de entorno de
// api_key_env, override (una clave recién escrita, aún sin guardar, que ocupa el
// lugar de api_key_ref) y el secreto api_key_ref de credentials.json.
func embeddingSettings(c EmbeddingsConfig, override, credsPath string) (embedding.Settings, error) {
	s := embedding.Settings{Provider: c.Provider, Endpoint: c.Endpoint, Model: c.Model}
	switch {
	case c.APIKeyEnv != "" && os.Getenv(c.APIKeyEnv) != "":
		s.APIKey = os.Getenv(c.APIKeyEnv)
	case override != "":
		s.APIKey = override
	case c.APIKeyRef != "":
		creds, err := config.LoadCredentials(credsPath)
		if err != nil {
			return s, err
		}
		key, ok := creds[c.APIKeyRef]
		if !ok || key == "" {
			return s, fmt.Errorf("embeddings: credential %q (api_key_ref) is not saved in %s", c.APIKeyRef, credsPath)
		}
		s.APIKey = key
	default:
		s.KeyEnv = c.APIKeyEnv // vacía o sin definir: el adaptador lo señala
	}
	return s, nil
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
	l.mu.Lock()
	l.credGen++
	l.mu.Unlock()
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

// GitHubModelsEndpoint es el endpoint de inferencia de GitHub Models.
const GitHubModelsEndpoint = embedding.GitHubModelsEndpoint

// IsGitHubModels indica si endpoint es de GitHub Models.
func IsGitHubModels(endpoint string) bool { return embedding.IsGitHubModels(endpoint) }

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
