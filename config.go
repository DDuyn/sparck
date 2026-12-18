package library

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// LoadConfig lee un library.yaml. Las rutas relativas (índice y Fuentes) se
// resuelven respecto a la carpeta del propio archivo.
func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("config: parse %s: %w", path, err)
	}
	base := filepath.Dir(path)
	cfg.Index.Path = resolve(base, cfg.Index.Path)
	for i := range cfg.Sources {
		cfg.Sources[i].Path = resolve(base, cfg.Sources[i].Path)
	}
	return cfg, nil
}

func resolve(base, p string) string {
	if p == "" || filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(base, p)
}

// Config es la configuración de la biblioteca (library.yaml).
type Config struct {
	Index   IndexConfig    `yaml:"index"`
	Sources []SourceConfig `yaml:"sources"`
}

// IndexConfig sitúa el índice SQLite.
type IndexConfig struct {
	Path string `yaml:"path"`
}

// SourceConfig declara una Fuente: una carpeta raíz con Markdown.
type SourceConfig struct {
	Name    string   `yaml:"name"`
	Path    string   `yaml:"path"`
	Include []string `yaml:"include"`
	Exclude []string `yaml:"exclude"`
}

// DefaultExclude son las exclusiones habituales que se aplican cuando una
// Fuente no declara las suyas.
var DefaultExclude = []string{
	"**/.git/**",
	"**/node_modules/**",
	"**/bin/**",
	"**/obj/**",
}

// DefaultInclude es el patrón por defecto de una Fuente.
var DefaultInclude = []string{"**/*.md"}

// withDefaults devuelve una copia de la configuración con los valores por
// defecto aplicados.
func (c Config) withDefaults() Config {
	if c.Index.Path == "" {
		c.Index.Path = ".library/index.db"
	}
	srcs := make([]SourceConfig, len(c.Sources))
	for i, s := range c.Sources {
		if len(s.Include) == 0 {
			s.Include = DefaultInclude
		}
		if len(s.Exclude) == 0 {
			s.Exclude = DefaultExclude
		}
		srcs[i] = s
	}
	c.Sources = srcs
	return c
}

// validate comprueba que la configuración es utilizable.
func (c Config) validate() error {
	if len(c.Sources) == 0 {
		return errors.New("config: at least one source is required")
	}
	seen := map[string]bool{}
	for i, s := range c.Sources {
		if s.Name == "" {
			return fmt.Errorf("config: source #%d: name is required", i+1)
		}
		if s.Path == "" {
			return fmt.Errorf("config: source %q: path is required", s.Name)
		}
		if seen[s.Name] {
			return fmt.Errorf("config: duplicate source name %q", s.Name)
		}
		seen[s.Name] = true
		info, err := os.Stat(s.Path)
		if err != nil || !info.IsDir() {
			return fmt.Errorf("config: source %q: path %q does not exist or is not a directory", s.Name, s.Path)
		}
	}
	return nil
}
