// Package source recorre una Fuente y entrega sus documentos Markdown.
// Es el único paquete que lee el sistema de archivos de las Fuentes.
package source

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/bmatcuk/doublestar/v4"

	"github.com/DDuyn-ENC/library/internal/config"
	"github.com/DDuyn-ENC/library/internal/model"
)

// Walk lee todos los documentos de la Fuente que encajan con sus patrones
// include/exclude y llama a fn por cada uno. Se detiene en el primer error.
func Walk(src config.SourceConfig, fn func(model.Document) error) error {
	return filepath.WalkDir(src.Path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src.Path, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)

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
			return err
		}
		sum := sha256.Sum256(data)
		return fn(model.Document{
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
