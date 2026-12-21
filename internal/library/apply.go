package library

import (
	"context"

	"github.com/dduyn/sparck/internal/config"
	"github.com/dduyn/sparck/internal/configchange"
	"github.com/dduyn/sparck/internal/embedding"
)

// EmbeddingsError es una configuración de embeddings inutilizable, asociada al
// campo del formulario que la causa (Field: "provider", "endpoint", "model" o
// "key"; Code: "required", "unknown", "env-empty" o "not-saved") para que la
// interfaz lo muestre junto a él.
type EmbeddingsError = embedding.FieldError

// EmbeddingsErrors devuelve los *EmbeddingsError que contiene err, en el orden
// del formulario.
func EmbeddingsErrors(err error) []*EmbeddingsError { return embedding.FieldErrors(err) }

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
	_, err := resolveEmbeddings(id, c, key, l.credsPath)
	return err
}

// ErrConfigNotSaved indica que Apply aplicó la configuración pero no pudo
// escribirla: Sparck la usa hasta reiniciar y el archivo sigue con la anterior.
var ErrConfigNotSaved = configchange.ErrNotSaved

// ApplyOptions son los efectos secundarios de Apply, que solo se ejecutan si la
// configuración es válida y se ha aplicado.
type ApplyOptions struct {
	ConfigPath      string // si no está vacío, el YAML donde se escribe cfg
	CredentialName  string // clave nueva de credentials.json; vacía: no se guarda
	CredentialValue string
}

// Apply valida cfg, la aplica con Reconfigure y solo entonces la escribe en
// ConfigPath: una configuración que Sparck no puede abrir no llega a disco. La
// secuencia vive en internal/configchange.
func (l *Library) Apply(ctx context.Context, cfg Config, opts ApplyOptions) (IndexReport, error) {
	t := &changeTarget{l: l}
	err := configchange.Apply(ctx, t, config.Save, configchange.Change{
		Config: cfg, Path: opts.ConfigPath, CredentialName: opts.CredentialName, CredentialValue: opts.CredentialValue,
	})
	return t.report, err
}

// changeTarget adapta la fachada a configchange.Target y recuerda el informe
// del indexado.
type changeTarget struct {
	l      *Library
	report IndexReport
}

func (t *changeTarget) Validate(cfg Config, key string) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	return t.l.ValidateEmbeddings(cfg.Embeddings, key)
}

func (t *changeTarget) SaveCredential(name, value string) error {
	return t.l.SaveCredential(name, value)
}

func (t *changeTarget) Reconfigure(ctx context.Context, cfg Config) error {
	var err error
	t.report, err = t.l.Reconfigure(ctx, cfg)
	return err
}
