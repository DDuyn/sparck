package library

import (
	"errors"
	"os"

	"github.com/dduyn/sparck/internal/config"
	"github.com/dduyn/sparck/internal/source"
)

// FieldError es un error de validación asociado a un campo de una Fuente (ver
// config.FieldError).
type FieldError = config.FieldError

// FieldErrors devuelve todos los errores de campo que contiene err (ver
// config.FieldErrors).
func FieldErrors(err error) []*FieldError { return config.FieldErrors(err) }

// previewLimit es el tope de archivos que PreviewSource cuenta: pegar una ruta
// enorme (la raíz del disco) no debe recorrerla entera.
const previewLimit = 10000

// SourcePreview es lo que se sabe de una carpeta antes de añadirla como Fuente.
type SourcePreview struct {
	Exists    bool // la ruta existe
	IsDir     bool // y es una carpeta
	Markdown  int  // Documentos que encajan con include/exclude
	Truncated bool // hay más de Markdown: se dejó de contar
}

// PreviewSource indica si path existe, si es una carpeta y cuántos Documentos
// Markdown tendría como Fuente con esos include/exclude (vacíos = los de por
// defecto; los exclude se suman a los de por defecto, como en la configuración).
func PreviewSource(path string, include, exclude []string) SourcePreview {
	info, err := os.Stat(path)
	if err != nil {
		return SourcePreview{}
	}
	if !info.IsDir() {
		return SourcePreview{Exists: true}
	}
	src := Config{Sources: []SourceConfig{{Name: "preview", Path: path, Include: include, Exclude: exclude}}}.WithDefaults().Sources[0]
	n, err := source.Count(src, previewLimit)
	return SourcePreview{Exists: true, IsDir: true, Markdown: n, Truncated: errors.Is(err, source.ErrLimit)}
}

// Config devuelve una copia de la configuración vigente (la última aplicada con
// Open o Reconfigure), con los valores por defecto.
func (l *Library) Config() Config {
	l.mu.RLock()
	defer l.mu.RUnlock()
	cfg := l.cfg
	cfg.Sources = make([]SourceConfig, len(l.cfg.Sources))
	for i, s := range l.cfg.Sources {
		s.Include = append([]string(nil), s.Include...)
		s.Exclude = append([]string(nil), s.Exclude...)
		cfg.Sources[i] = s
	}
	cfg.Classify = append([]ClassifyRule(nil), l.cfg.Classify...)
	return cfg
}
