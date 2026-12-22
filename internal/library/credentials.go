package library

import (
	"context"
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

// Fuentes de la clave de un Proveedor (KeyState.Source).
const (
	KeyFromEnv   = provider.KeyFromEnv
	KeyFromTyped = provider.KeyFromTyped
	KeyFromSaved = provider.KeyFromSaved
	KeyNone      = provider.KeyNone
)

// embeddingsRequest es la configuración de embeddings como la entiende
// provider. typed es una clave recién escrita, aún sin guardar.
func embeddingsRequest(c EmbeddingsConfig, typed string) provider.Request {
	return provider.Request{
		Section: "embeddings", Adapter: c.Provider, Endpoint: c.Endpoint, Model: c.Model,
		KeyEnv: c.APIKeyEnv, KeyRef: c.APIKeyRef, TypedKey: typed,
	}
}

// keys es de donde salen las claves de la biblioteca.
func (l *Library) keys() provider.Keys {
	return provider.Keys{CredentialsPath: l.credsPath, Getenv: l.getenv}
}

// KeyState describe la clave de un Proveedor sin exponerla.
type KeyState struct {
	Source string // KeyFromEnv, KeyFromTyped, KeyFromSaved o KeyNone
	Saved  bool   // hay un secreto guardado con el api_key_ref de la configuración
	Hint   string // últimos caracteres del secreto guardado; vacío si no hay o es corto
}

// LibrarianKey es EmbeddingsKey para la sección librarian.
func (l *Library) LibrarianKey(c LibrarianConfig, typed string) KeyState {
	return l.keyState(librarianRequest(c, typed), c.APIKeyRef)
}

// EmbeddingsKey dice de dónde saldría la clave de c y qué hay guardado con su
// api_key_ref, para que la interfaz lo muestre. typed es una clave recién
// escrita, aún sin guardar.
func (l *Library) EmbeddingsKey(c EmbeddingsConfig, typed string) KeyState {
	return l.keyState(embeddingsRequest(c, typed), c.APIKeyRef)
}

func (l *Library) keyState(r provider.Request, ref string) KeyState {
	st := KeyState{Source: KeyNone}
	if source, _, err := l.keys().Key(r); err == nil {
		st.Source = source
	}
	if ref != "" {
		st.Saved = l.HasCredential(ref)
		st.Hint = l.CredentialHint(ref)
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

// Purpose es para qué se usa un Proveedor (ver provider.Purpose).
type Purpose = provider.Purpose

const (
	ForEmbeddings = provider.Embeddings
	ForLibrarian  = provider.Librarian
)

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
	s, err := l.keys().Validate("", embeddingsRequest(c, key))
	if err != nil {
		return err
	}
	return embedding.Check(ctx, s)
}

// EmbeddingModels lista los modelos del Proveedor de c (ErrNoModelList si no los
// ofrece). key funciona como en TestEmbeddings.
func (l *Library) EmbeddingModels(ctx context.Context, c EmbeddingsConfig, key string) ([]string, error) {
	return l.models(ctx, embeddingsRequest(c, key))
}

// LibrarianModels es EmbeddingModels para la sección librarian.
func (l *Library) LibrarianModels(ctx context.Context, c LibrarianConfig, key string) ([]string, error) {
	return l.models(ctx, librarianRequest(c, key))
}

func (l *Library) models(ctx context.Context, r provider.Request) ([]string, error) {
	s, keyErr := l.keys().Settings(r)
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
