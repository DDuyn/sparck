package library

import (
	"context"
	"errors"
	"fmt"
	"os"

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
var ErrConfigNotSaved = errors.New("config: applied but not saved")

// ApplyOptions son los efectos secundarios de Apply, que solo se ejecutan si la
// configuración es válida y se ha aplicado.
type ApplyOptions struct {
	ConfigPath      string // si no está vacío, el YAML donde se escribe cfg
	CredentialName  string // clave nueva de credentials.json; vacía: no se guarda
	CredentialValue string
}

// Apply valida cfg, la aplica con Reconfigure y solo entonces la escribe en
// ConfigPath: una configuración que Sparck no puede abrir no llega a disco. La
// clave nueva se valida y se guarda antes de aplicar (el Proveedor la lee de
// credentials.json), pero solo si el resto de la configuración es válida.
func (l *Library) Apply(ctx context.Context, cfg Config, opts ApplyOptions) (IndexReport, error) {
	cfg = cfg.WithDefaults()
	if err := cfg.Validate(); err != nil {
		return IndexReport{}, err
	}
	if err := l.ValidateEmbeddings(cfg.Embeddings, opts.CredentialValue); err != nil {
		return IndexReport{}, err
	}
	if opts.CredentialValue != "" {
		if err := l.SaveCredential(opts.CredentialName, opts.CredentialValue); err != nil {
			return IndexReport{}, err
		}
	}
	rep, err := l.Reconfigure(ctx, cfg)
	if err != nil {
		return rep, err
	}
	if opts.ConfigPath != "" {
		if err := SaveConfig(opts.ConfigPath, cfg); err != nil {
			return rep, errors.Join(ErrConfigNotSaved, err)
		}
	}
	return rep, nil
}
