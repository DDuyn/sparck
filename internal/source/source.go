// Package source recorre una Fuente y entrega sus documentos Markdown.
// Es el único paquete que lee el sistema de archivos de las Fuentes.
package source

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
	"unicode/utf8"

	"github.com/bmatcuk/doublestar/v4"

	"github.com/dduyn/sparck/internal/config"
	"github.com/dduyn/sparck/internal/model"
)

// Walk lee todos los documentos de la Fuente que encajan con sus patrones
// include/exclude y llama a visit por cada uno; un error de visit detiene el
// recorrido. Un archivo ilegible o que no es UTF-8 válido no detiene nada:
// se notifica con warn (ruta relativa y causa) y se continúa.
func Walk(src config.SourceConfig, visit func(model.Document) error, warn func(path string, err error)) error {
	return filepath.WalkDir(src.Path, func(p string, d fs.DirEntry, err error) error {
		rel, relErr := filepath.Rel(src.Path, p)
		if relErr != nil {
			return relErr
		}
		rel = filepath.ToSlash(rel)
		if err != nil {
			// No se puede leer una entrada o una carpeta: avisar y seguir.
			warn(rel, err)
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		if d.IsDir() {
			// Los patrones de carpeta se escriben como `**/x/**`, que no casan
			// con la carpeta "x" a secas; probamos con un hijo ficticio ("x/_")
			// para saltarnos el subárbol entero sin recorrerlo.
			if rel != "." && matchAny(src.Exclude, rel+"/_") {
				return filepath.SkipDir
			}
			return nil
		}
		if !matchAny(src.Include, rel) || matchAny(src.Exclude, rel) {
			return nil
		}

		data, err := os.ReadFile(p)
		if err != nil {
			warn(rel, err)
			return nil
		}
		if !utf8.Valid(data) {
			warn(rel, errors.New("file is not valid UTF-8"))
			return nil
		}
		sum := sha256.Sum256(data)
		var modTime time.Time
		if info, err := d.Info(); err == nil {
			modTime = info.ModTime()
		}
		return visit(model.Document{
			ModTime: modTime,
			Source:  src.Name,
			Path:    rel,
			Content: string(data),
			Hash:    hex.EncodeToString(sum[:]),
		})
	})
}

func matchAny(patterns []string, name string) bool {
	for _, p := range patterns {
		if ok, _ := doublestar.Match(p, name); ok {
			return true
		}
	}
	return false
}

// ErrLimit indica que Count dejó de contar al llegar al límite.
var ErrLimit = errors.New("source: count limit reached")

// Count cuenta los documentos Markdown de la Fuente sin entregarlos. Si hay
// más de limit, se detiene y devuelve limit con ErrLimit.
func Count(src config.SourceConfig, limit int) (int, error) {
	n := 0
	err := Walk(src, func(model.Document) error {
		n++
		if n >= limit {
			return ErrLimit
		}
		return nil
	}, func(string, error) {})
	return n, err
}
