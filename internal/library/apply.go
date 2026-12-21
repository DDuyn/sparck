package library

import (
	"context"
	"fmt"
	"os"

	"github.com/dduyn/sparck/internal/config"
	"github.com/dduyn/sparck/internal/configchange"
	"github.com/dduyn/sparck/internal/embedding"
)

// EmbeddingsError es una configuración de embeddings inutilizable, asociada al
// campo del formulario que la causa para que la interfaz lo muestre junto a él.
type EmbeddingsError struct {
	Field string // "model" o "key"
	Code  string // "required", "env-empty" o "not-saved"
	Env   string // nombre de la variable de entorno, si interviene
	msg   string
}

func (e *EmbeddingsError) Error() string { return e.msg }

// ValidateEmbeddings comprueba, sin tocar nada, que c se puede abrir: hay modelo
// y, cuando el adaptador necesita clave, se puede resolver (api_key_env con
// valor, key recién escrita o api_key_ref guardada). Los fallos son
// *EmbeddingsError.
func (l *Library) ValidateEmbeddings(c EmbeddingsConfig, key string) error {
	if c.Provider == "" || c.Provider == "none" {
		return nil
	}
	fail := func(field, code, env, format string, args ...any) error {
		return &EmbeddingsError{Field: field, Code: code, Env: env, msg: fmt.Sprintf(format, args...)}
	}
	if c.Model == "" {
		return fail("model", "required", "", "embeddings: model is required")
	}
	if key != "" || (c.APIKeyEnv != "" && os.Getenv(c.APIKeyEnv) != "") {
		return nil
	}
	if c.APIKeyRef != "" {
		if !l.HasCredential(c.APIKeyRef) {
			return fail("key", "not-saved", "", "embeddings: credential %q (api_key_ref) is not saved", c.APIKeyRef)
		}
		return nil
	}
	switch {
	case c.APIKeyEnv != "":
		return fail("key", "env-empty", c.APIKeyEnv, "embeddings: environment variable %s (api_key_env) is empty or unset", c.APIKeyEnv)
	case c.Provider == "openai" && (c.Endpoint == "" || embedding.IsGitHubModels(c.Endpoint)):
		return fail("key", "required", "", "embeddings: this provider needs a key (api_key_ref or api_key_env)")
	}
	return nil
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
