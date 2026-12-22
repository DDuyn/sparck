package library

import (
	"context"
	"errors"

	"github.com/dduyn/sparck/internal/config"
	"github.com/dduyn/sparck/internal/provider"
)

// EmbeddingsError es una configuración de embeddings inutilizable, asociada al
// campo del formulario que la causa (Field: "provider", "endpoint", "model" o
// "key"; Code: "required", "unknown", "env-empty" o "not-saved") para que la
// interfaz lo muestre junto a él.
type EmbeddingsError = provider.FieldError

// EmbeddingsErrors devuelve los *EmbeddingsError que contiene err, en el orden
// del formulario.
func EmbeddingsErrors(err error) []*EmbeddingsError { return provider.FieldErrors(err) }

// ValidateEmbeddings comprueba, sin tocar nada, que c se puede abrir con el
// Proveedor que se deduce de ella: las reglas de su entrada del catálogo y que
// la clave se pueda resolver. Los fallos son *EmbeddingsError (ver
// EmbeddingsErrors).
func (l *Library) ValidateEmbeddings(c EmbeddingsConfig, key string) error {
	return l.ValidateProvider("", c, key)
}

// ValidateProvider es ValidateEmbeddings para el Proveedor id del catálogo, que
// el formulario conoce aunque c no lo distinga (un «Otro compatible» sin
// endpoint se parece a OpenAI).
func (l *Library) ValidateProvider(id string, c EmbeddingsConfig, key string) error {
	_, err := l.keys().Validate(id, embeddingsRequest(c, key))
	return err
}

// ErrConfigNotSaved indica que Apply aplicó la configuración pero no pudo
// escribirla: Sparck la usa hasta reiniciar y el archivo sigue con la anterior.
var ErrConfigNotSaved = errors.New("config: applied but not saved")

// ApplyOptions son los efectos secundarios de Apply, que solo se ejecutan si la
// configuración es válida y se ha aplicado.
type ApplyOptions struct {
	ConfigPath string // si no está vacío, el YAML donde se escribe cfg
	// Purpose es la sección del formulario que se guarda: ProviderID y
	// CredentialValue son suyos, y solo sus fallos son *EmbeddingsError. Vacío:
	// los embeddings.
	Purpose         Purpose
	ProviderID      string // Proveedor del catálogo contra el que validar; vacío: el que se deduce de cfg
	CredentialName  string // clave nueva de credentials.json; vacía: no se guarda
	CredentialValue string
}

// Apply valida cfg una sola vez, guarda la Credencial nueva, la aplica y solo
// entonces escribe el YAML: una configuración que Sparck no puede abrir no llega
// a disco. La clave va antes de aplicar porque el Proveedor la lee de
// credentials.json: si aplicar falla, queda guardada aunque el archivo no
// cambie. Si se aplica pero no se puede escribir, el error envuelve a
// ErrConfigNotSaved.
func (l *Library) Apply(ctx context.Context, cfg Config, opts ApplyOptions) (IndexReport, error) {
	cfg = cfg.WithDefaults()
	if err := cfg.Validate(); err != nil {
		return IndexReport{}, err
	}
	// La única validación: los ajustes resueltos sirven después para construir el
	// Proveedor, sin volver a leer la clave.
	settings, librarian, err := l.validateProviders(cfg, opts)
	if err != nil {
		return IndexReport{}, err
	}
	cls, err := newClassifier(cfg)
	if err != nil {
		return IndexReport{}, err
	}
	embeddings, err := providerFrom(cfg, settings)
	if err != nil {
		return IndexReport{}, err
	}
	if opts.CredentialValue != "" {
		if err := l.SaveCredential(opts.CredentialName, opts.CredentialValue); err != nil {
			return IndexReport{}, err
		}
	}
	report, err := l.reconfigure(ctx, cfg, cls, embeddings, librarian)
	if err != nil {
		return report, err
	}
	if opts.ConfigPath != "" {
		if err := config.Save(opts.ConfigPath, cfg); err != nil {
			return report, errors.Join(ErrConfigNotSaved, err)
		}
	}
	return report, nil
}

// validateProviders resuelve y valida las dos secciones de Proveedor de cfg. Los
// fallos de la sección de opts.Purpose son *EmbeddingsError, para mostrarlos
// junto a su campo; los de la otra no corresponden a ningún campo del formulario.
func (l *Library) validateProviders(cfg Config, opts ApplyOptions) (embeddings, librarian provider.Settings, err error) {
	if opts.Purpose == ForLibrarian {
		embeddings, err = l.keys().Validate("", embeddingsRequest(cfg.Embeddings, ""))
		if err != nil {
			return embeddings, librarian, notAField(err)
		}
		librarian, err = l.keys().Validate(opts.ProviderID, librarianRequest(cfg.Librarian, opts.CredentialValue))
		return embeddings, librarian, err
	}
	embeddings, err = l.keys().Validate(opts.ProviderID, embeddingsRequest(cfg.Embeddings, opts.CredentialValue))
	if err != nil {
		return embeddings, librarian, err
	}
	librarian, err = librarianSettings(cfg.Librarian, l.keys())
	return embeddings, librarian, err
}

// notAField quita a err su condición de *EmbeddingsError.
func notAField(err error) error { return errors.New(err.Error()) }
