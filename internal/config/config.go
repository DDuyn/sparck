// Package config carga, completa con valores por defecto y valida la
// configuración de la biblioteca (library.yaml).
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config es la configuración de la biblioteca.
type Config struct {
	Server  ServerConfig   `yaml:"server"`
	Index   IndexConfig    `yaml:"index"`
	Sources []SourceConfig `yaml:"sources"`
	// Classify son las reglas de Clasificación, en orden (gana la primera que
	// encaja). Vacío = reglas por defecto.
	Classify []ClassifyRule `yaml:"classify"`
	// Embeddings configura la búsqueda semántica (opcional).
	Embeddings EmbeddingsConfig `yaml:"embeddings"`
}

// EmbeddingsConfig configura el Proveedor de embeddings.
type EmbeddingsConfig struct {
	Provider  string `yaml:"provider"`    // "none" (por defecto), "ollama" u "openai" (cualquier API compatible)
	Endpoint  string `yaml:"endpoint"`    // URL base del Proveedor; vacío = la de por defecto del adaptador
	Model     string `yaml:"model"`       // modelo del Proveedor
	APIKeyEnv string `yaml:"api_key_env"` // variable de entorno con la clave (nunca la clave en el YAML)
	BatchSize int    `yaml:"batch_size"`  // Fragmentos por petición al Proveedor
}

// ClassifyRule asigna un Tipo a las rutas que casan con un glob.
type ClassifyRule struct {
	Pattern string `yaml:"pattern"`
	Type    string `yaml:"type"`
}

// ServerConfig configura el servidor web.
type ServerConfig struct {
	Addr string `yaml:"addr"`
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
	Exclude []string `yaml:"exclude"` // se suma a defaultExclude
}

const (
	defaultAddr      = "127.0.0.1:7777"
	defaultIndexPath = ".library/index.db"

	defaultEmbeddingsProvider = "none"
	defaultBatchSize          = 32
)

var (
	defaultInclude = []string{"**/*.md"}
	defaultExclude = []string{"**/.git/**", "**/node_modules/**", "**/bin/**", "**/obj/**"}
)

// Load lee un library.yaml. Las rutas relativas (índice y Fuentes) se
// resuelven respecto a la carpeta del propio archivo.
func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("config: parse %s: %w", path, err)
	}
	if cfg.Index.Path == "" {
		cfg.Index.Path = defaultIndexPath // relativo: se resuelve junto al archivo
	}
	base := filepath.Dir(path)
	cfg.Index.Path = resolve(base, cfg.Index.Path)
	for i := range cfg.Sources {
		cfg.Sources[i].Path = resolve(base, cfg.Sources[i].Path)
	}
	return cfg.WithDefaults(), nil
}

func resolve(base, p string) string {
	if p == "" || filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(base, p)
}

// WithDefaults devuelve una copia con los valores por defecto aplicados. Es
// idempotente. Los exclude de cada Fuente se suman a los de por defecto.
func (c Config) WithDefaults() Config {
	if c.Server.Addr == "" {
		c.Server.Addr = defaultAddr
	}
	if c.Index.Path == "" {
		c.Index.Path = defaultIndexPath
	}
	if c.Embeddings.Provider == "" {
		c.Embeddings.Provider = defaultEmbeddingsProvider
	}
	if c.Embeddings.BatchSize == 0 {
		c.Embeddings.BatchSize = defaultBatchSize
	}
	srcs := make([]SourceConfig, len(c.Sources))
	for i, s := range c.Sources {
		if len(s.Include) == 0 {
			s.Include = append([]string(nil), defaultInclude...)
		}
		s.Exclude = mergeUnique(defaultExclude, s.Exclude)
		srcs[i] = s
	}
	c.Sources = srcs
	return c
}

func mergeUnique(base, extra []string) []string {
	out := append([]string(nil), base...)
	seen := map[string]bool{}
	for _, p := range base {
		seen[p] = true
	}
	for _, p := range extra {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

// Validate comprueba que la configuración es utilizable.
func (c Config) Validate() error {
	if c.Embeddings.BatchSize < 0 {
		return fmt.Errorf("config: embeddings.batch_size must not be negative, got %d", c.Embeddings.BatchSize)
	}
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
		if strings.Contains(s.Name, "/") {
			return fmt.Errorf("config: source %q: name must not contain %q (it is part of document URLs)", s.Name, "/")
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
