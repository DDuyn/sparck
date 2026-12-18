package source

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/fsnotify/fsnotify"

	"github.com/DDuyn-ENC/library/internal/config"
)

// Watch vigila las carpetas de las Fuentes (también las nuevas) y llama a
// changed cada vez que algo que puede afectar al índice cambia: un archivo que
// encaja con include/exclude, un borrado o renombrado, o una carpeta. Registra
// todas las carpetas antes de volver; después sigue en segundo plano hasta que
// ctx se cancela, y done se cierra cuando ya no queda ninguna goroutine.
func Watch(ctx context.Context, srcs []config.SourceConfig, changed func()) (done <-chan struct{}, err error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	for _, s := range srcs {
		if err := addTree(w, s, s.Path); err != nil {
			w.Close()
			return nil, err
		}
	}
	fin := make(chan struct{})
	go func() {
		defer close(fin)
		defer w.Close()
		for {
			select {
			case <-ctx.Done():
				return
			case ev, ok := <-w.Events:
				if !ok {
					return
				}
				for _, s := range srcs {
					if handle(w, s, ev) {
						changed()
						break
					}
				}
			case _, ok := <-w.Errors:
				if !ok {
					return
				}
				// Un error del vigilante (p. ej. cola desbordada) puede haber
				// perdido eventos: reindexar por si acaso.
				changed()
			}
		}
	}()
	return fin, nil
}

// handle decide si el evento ev afecta a la Fuente s, y registra las carpetas
// nuevas.
func handle(w *fsnotify.Watcher, s config.SourceConfig, ev fsnotify.Event) bool {
	rel, err := filepath.Rel(s.Path, ev.Name)
	if err != nil || rel == ".." || len(rel) > 2 && rel[:3] == ".."+string(filepath.Separator) {
		return false
	}
	rel = filepath.ToSlash(rel)
	if matchAny(s.Exclude, rel) || (rel != "." && matchAny(s.Exclude, rel+"/_")) {
		return false
	}
	if ev.Has(fsnotify.Create) {
		if info, err := os.Stat(ev.Name); err == nil && info.IsDir() {
			// Los archivos creados antes de registrar la carpeta no emiten
			// evento: el indexado que provoca este los recoge.
			_ = addTree(w, s, ev.Name)
			return true
		}
	}
	return matchAny(s.Include, rel)
}

func addTree(w *fsnotify.Watcher, s config.SourceConfig, root string) error {
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == s.Path {
				return err
			}
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(s.Path, p)
		rel = filepath.ToSlash(rel)
		if rel != "." && matchAny(s.Exclude, rel+"/_") {
			return filepath.SkipDir
		}
		if err := w.Add(p); err != nil && p == s.Path {
			return err
		}
		return nil
	})
}
