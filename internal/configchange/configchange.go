// Package configchange orquesta un cambio de configuración: valida, guarda la
// clave nueva, aplica y solo entonces escribe el archivo, de modo que una
// configuración que Sparck no puede abrir nunca llega a disco.
package configchange

import (
	"context"
	"errors"

	"github.com/dduyn/sparck/internal/config"
)

// ErrNotSaved indica que la configuración se aplicó pero no se pudo escribir:
// Sparck la usa hasta reiniciar y el archivo sigue con la anterior.
var ErrNotSaved = errors.New("config: applied but not saved")

// Target es lo que recibe el cambio: la aplicación en marcha.
type Target interface {
	// Validate comprueba cfg (ya con sus valores por defecto) sin tocar nada;
	// key es la clave recién escrita, aún sin guardar.
	Validate(cfg config.Config, key string) error
	SaveCredential(name, value string) error
	Reconfigure(ctx context.Context, cfg config.Config) error
}

// Change es la configuración nueva y lo que hay que guardar con ella.
type Change struct {
	Config          config.Config
	Path            string // YAML donde se escribe; vacío: no se escribe
	CredentialName  string // clave nueva de credentials.json; vacía: no se guarda
	CredentialValue string
}

// Apply valida c, guarda su clave, la aplica en t y la escribe con save. La
// clave va antes de aplicar porque el Proveedor la lee de credentials.json: si
// aplicar falla, queda guardada aunque el archivo no cambie.
func Apply(ctx context.Context, t Target, save func(path string, cfg config.Config) error, c Change) error {
	cfg := c.Config.WithDefaults()
	if err := t.Validate(cfg, c.CredentialValue); err != nil {
		return err
	}
	if c.CredentialValue != "" {
		if err := t.SaveCredential(c.CredentialName, c.CredentialValue); err != nil {
			return err
		}
	}
	if err := t.Reconfigure(ctx, cfg); err != nil {
		return err
	}
	if c.Path != "" {
		if err := save(c.Path, cfg); err != nil {
			return errors.Join(ErrNotSaved, err)
		}
	}
	return nil
}
