// Package config carga, completa con valores por defecto y valida la
// configuración de la biblioteca (sparck.yaml).
package config

import (
	"errors"
	"fmt"
	"io/fs"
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
	Classify []ClassifyRule `yaml:"classify,omitempty"`
	// Embeddings configura la búsqueda semántica (opcional).
	Embeddings EmbeddingsConfig `yaml:"embeddings"`
	// Librarian configura el Proveedor y el modelo que responden preguntas.
	Librarian LibrarianConfig `yaml:"librarian"`
}

// LibrarianConfig configura el Proveedor del Bibliotecario.
type LibrarianConfig struct {
	Provider  string `yaml:"provider"`              // "none" (por defecto), "ollama", "openai" (cualquier API compatible) o "copilot"
	Model     string `yaml:"model,omitempty"`       // modelo que responde
	Endpoint  string `yaml:"endpoint,omitempty"`    // URL base del Proveedor; vacío = la de por defecto del adaptador
	APIKeyEnv string `yaml:"api_key_env,omitempty"` // variable de entorno con la clave; tiene prioridad sobre api_key_ref
	APIKeyRef string `yaml:"api_key_ref,omitempty"` // nombre de la clave en credentials.json
}

// EmbeddingsConfig configura el Proveedor de embeddings.
type EmbeddingsConfig struct {
	Provider  string `yaml:"provider"`              // "none" (por defecto), "ollama" u "openai" (cualquier API compatible)
	Endpoint  string `yaml:"endpoint,omitempty"`    // URL base del Proveedor; vacío = la de por defecto del adaptador
	Model     string `yaml:"model,omitempty"`       // modelo del Proveedor
	APIKeyEnv string `yaml:"api_key_env,omitempty"` // variable de entorno con la clave (nunca la clave en el YAML); tiene prioridad sobre api_key_ref
	APIKeyRef string `yaml:"api_key_ref,omitempty"` // nombre de la clave en credentials.json (nunca la clave en el YAML)
	BatchSize int    `yaml:"batch_size"`            // Fragmentos por petición al Proveedor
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
	defaultIndexPath = ".sparck/index.db"

	defaultProvider  = "none"
	defaultBatchSize = 32
)

var (
	defaultInclude = []string{"**/*.md"}
	defaultExclude = []string{"**/.git/**", "**/node_modules/**", "**/bin/**", "**/obj/**"}
)

// Load lee un sparck.yaml. Las rutas relativas (índice y Fuentes) se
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

// Search indica dónde buscar el archivo de configuración.
type Search struct {
	Explicit string // -config ruta; si se da, es la única que se mira
	WorkDir  string // carpeta actual; vacío = "."
	UserDir  string // carpeta de usuario de Sparck; vacío = os.UserConfigDir()/sparck
}

// File es el archivo de configuración que se usa.
type File struct {
	Path   string // dónde está o, si no existe, dónde se creará al primer guardado
	Exists bool
}

// ConfigFileName es el nombre del archivo de configuración.
const ConfigFileName = "sparck.yaml"

// ResolveUserDir devuelve la carpeta de usuario de Sparck: override si no está
// vacío y, si lo está, os.UserConfigDir()/sparck. De ella salen el sparck.yaml
// por defecto y credentials.json.
func ResolveUserDir(override string) (string, error) {
	if override != "" {
		return override, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("config: user config dir: %w", err)
	}
	return filepath.Join(base, "sparck"), nil
}

// Find resuelve el archivo de configuración (-config, carpeta actual, carpeta
// de usuario, en ese orden) y lo carga. Si no existe ninguno, devuelve la
// configuración por defecto sin Fuentes, con el índice en la carpeta de
// usuario, y File{Exists: false}.
func Find(s Search) (Config, File, error) {
	if s.Explicit != "" {
		if _, err := os.Stat(s.Explicit); errors.Is(err, fs.ErrNotExist) {
			// Ruta nueva: arranque en limpio, con el archivo y el índice junto a ella.
			cfg := Config{Index: IndexConfig{Path: resolve(filepath.Dir(s.Explicit), defaultIndexPath)}}
			return cfg.WithDefaults(), File{Path: s.Explicit}, nil
		}
		cfg, err := Load(s.Explicit)
		return cfg, File{Path: s.Explicit, Exists: err == nil}, err
	}
	workDir := s.WorkDir
	if workDir == "" {
		workDir = "."
	}
	userDir, err := ResolveUserDir(s.UserDir)
	if err != nil {
		return Config{}, File{}, err
	}
	for _, dir := range []string{workDir, userDir} {
		p := filepath.Join(dir, ConfigFileName)
		if _, err := os.Stat(p); err == nil {
			cfg, err := Load(p)
			return cfg, File{Path: p, Exists: err == nil}, err
		}
	}
	p := filepath.Join(userDir, ConfigFileName)
	cfg := Config{Index: IndexConfig{Path: resolve(userDir, defaultIndexPath)}}
	return cfg.WithDefaults(), File{Path: p}, nil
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
		c.Embeddings.Provider = defaultProvider
	}
	if c.Librarian.Provider == "" {
		c.Librarian.Provider = defaultProvider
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

// FieldError es un error de validación asociado a un campo de una Fuente, para
// que la interfaz lo muestre junto al campo que falla.
type FieldError struct {
	Source int    // índice de la Fuente (desde 0)
	Field  string // "name" o "path"
	Code   string // "required", "slash", "duplicate" o "not-a-directory"
	msg    string
}

func (e *FieldError) Error() string { return e.msg }

// Validate comprueba que la configuración es utilizable. Los errores de las
// Fuentes son *FieldError y se devuelven todos a la vez (unidos con
// errors.Join; ver FieldErrors), como mucho uno por campo y Fuente.
func (c Config) Validate() error {
	if c.Embeddings.BatchSize < 0 {
		return fmt.Errorf("config: embeddings.batch_size must not be negative, got %d", c.Embeddings.BatchSize)
	}
	var errs []error
	seen := map[string]bool{}
	for i, s := range c.Sources {
		fail := func(field, code, format string, args ...any) {
			errs = append(errs, &FieldError{Source: i, Field: field, Code: code, msg: fmt.Sprintf(format, args...)})
		}
		switch {
		case s.Name == "":
			fail("name", "required", "config: source #%d: name is required", i+1)
		case strings.Contains(s.Name, "/"):
			fail("name", "slash", "config: source %q: name must not contain %q (it is part of document URLs)", s.Name, "/")
		case seen[s.Name]:
			fail("name", "duplicate", "config: duplicate source name %q", s.Name)
		}
		seen[s.Name] = true
		if s.Path == "" {
			fail("path", "required", "config: source %q: path is required", s.Name)
			continue
		}
		if info, err := os.Stat(s.Path); err != nil || !info.IsDir() {
			fail("path", "not-a-directory", "config: source %q: path %q does not exist or is not a directory", s.Name, s.Path)
		}
	}
	return errors.Join(errs...)
}

// FieldErrors devuelve todos los *FieldError que contiene err, en el orden en
// que Validate los generó.
func FieldErrors(err error) []*FieldError {
	var out []*FieldError
	var walk func(error)
	walk = func(e error) {
		switch e := e.(type) {
		case nil:
		case *FieldError:
			out = append(out, e)
		case interface{ Unwrap() []error }:
			for _, c := range e.Unwrap() {
				walk(c)
			}
		case interface{ Unwrap() error }:
			walk(e.Unwrap())
		}
	}
	walk(err)
	return out
}

// Save escribe cfg en path de forma atómica: serializa a un archivo temporal de
// la misma carpeta y lo renombra sobre el destino, así que un fallo no deja un
// archivo a medias ni toca el original. Crea la carpeta si no existe. Las rutas
// se guardan tal como vienen en cfg; los comentarios del archivo anterior se
// pierden (ver HasComments).
func Save(path string, cfg Config) (err error) {
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("config: encode: %w", err)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".sparck-*.yaml.tmp")
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	defer func() {
		if err != nil {
			_ = os.Remove(tmp.Name())
		}
	}()
	if _, err = tmp.Write(data); err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		mode := os.FileMode(0o644)
		if info, serr := os.Stat(path); serr == nil {
			mode = info.Mode().Perm() // se respetan los permisos del archivo anterior
		}
		err = os.Chmod(tmp.Name(), mode)
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		return fmt.Errorf("config: save %s: %w", path, err)
	}
	return nil
}

// HasComments indica si el archivo YAML de path tiene comentarios, que Save
// perdería al reescribirlo. Un archivo que no existe no los tiene.
func HasComments(path string) (bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("config: %w", err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return false, fmt.Errorf("config: parse %s: %w", path, err)
	}
	return nodeHasComments(&doc), nil
}

func nodeHasComments(n *yaml.Node) bool {
	if n == nil {
		return false
	}
	if n.HeadComment != "" || n.LineComment != "" || n.FootComment != "" {
		return true
	}
	for _, c := range n.Content {
		if nodeHasComments(c) {
			return true
		}
	}
	return false
}
