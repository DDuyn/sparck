package library

import (
	"errors"

	"github.com/dduyn/sparck/internal/provider"
)

// librarianRequest es la configuración del Bibliotecario como la entiende el
// paquete provider.
func librarianRequest(c LibrarianConfig) provider.Request {
	return provider.Request{
		Section: "librarian", Adapter: c.Provider, Endpoint: c.Endpoint, Model: c.Model,
		KeyEnv: c.APIKeyEnv, KeyRef: c.APIKeyRef,
	}
}

// librarianSettings resuelve y valida la sección librarian. El error no es un
// *EmbeddingsError: no corresponde a ningún campo del formulario de embeddings.
func librarianSettings(c LibrarianConfig, keys provider.Keys) (provider.Settings, error) {
	s, err := keys.Validate("", librarianRequest(c))
	if err != nil {
		return s, errors.New(err.Error())
	}
	return s, nil
}
