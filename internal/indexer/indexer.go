// Package indexer orquesta la escritura del índice: el indexado de las Fuentes
// (source → classify → mdparse → store) y la cola que calcula en segundo plano
// los embeddings de los Fragmentos que no los tienen.
package indexer

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/dduyn/sparck/internal/classify"
	"github.com/dduyn/sparck/internal/config"
	"github.com/dduyn/sparck/internal/mdparse"
	"github.com/dduyn/sparck/internal/model"
	"github.com/dduyn/sparck/internal/source"
)

// DocumentStore es lo que el indexado necesita del índice.
type DocumentStore interface {
	// Indexed devuelve lo que el índice recuerda de cada Documento.
	Indexed(ctx context.Context) (map[model.DocKey]model.Indexed, error)
	// Begin abre un lote de escrituras atómico.
	Begin(ctx context.Context) (Batch, error)
}

// Batch es un lote de escrituras: o se confirma entero o no queda nada.
type Batch interface {
	Replace(ctx context.Context, d model.Document) error
	Delete(ctx context.Context, k model.DocKey) error
	Commit() error
	// Rollback descarta el lote; es seguro llamarlo tras Commit.
	Rollback()
}

// Report resume el resultado de un indexado.
type Report struct {
	Added     int      // Documentos nuevos
	Modified  int      // Documentos cuyo contenido o Tipo cambió
	Deleted   int      // Documentos que ya no existen en disco
	Unchanged int      // Documentos idénticos, no reprocesados
	Warnings  []string // archivos o carpetas que no se pudieron leer
}

// Indexer sincroniza el índice con las Fuentes: recorre el disco, clasifica y
// trocea lo nuevo o modificado y lo escribe en una única transacción. Las
// ejecuciones se serializan, así que se puede llamar a Run desde varias
// goroutines (la CLI, el vigilante) sin que se pisen.
type Indexer struct {
	store      DocumentStore
	sources    []config.SourceConfig
	classifier classify.Classifier
	indexed    func() // se llama tras cada indexado confirmado (p. ej. para embeber lo nuevo)

	mu sync.Mutex // serializa Run

	lastMu sync.Mutex
	last   Run // el último indexado, para quien quiera consultarlo
}

// Run describe un indexado ya terminado.
type Run struct {
	At     time.Time // cuándo terminó; cero si aún no hubo ninguno
	Report Report    // vacío si falló
	Err    error     // el error, si falló
}

// New crea un Indexer. indexed, si no es nil, se llama tras cada indexado que
// se confirma.
func New(st DocumentStore, sources []config.SourceConfig, cls classify.Classifier, indexed func()) *Indexer {
	return &Indexer{store: st, sources: sources, classifier: cls, indexed: indexed}
}

// Run sincroniza el índice con el disco: solo se reescriben los Documentos
// nuevos o modificados (por hash y por Tipo) y se eliminan los que ya no
// existen. Un archivo o carpeta que no se puede leer genera un aviso, no un
// error, y conserva lo que tenía indexado.
func (ix *Indexer) Run(ctx context.Context) (Report, error) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	return ix.runLocked(ctx)
}

// Reconfigure sustituye las Fuentes y el clasificador y sincroniza el índice
// con ellos: los Documentos de las Fuentes quitadas se borran (con sus
// Fragmentos, vectores y enlaces) y los de las nuevas se indexan. Espera a que
// acabe el indexado en curso. Si el indexado falla, el índice no cambia y la
// configuración anterior se conserva. applied se llama, con el cambio ya
// confirmado, para que el llamador actualice lo suyo.
func (ix *Indexer) Reconfigure(ctx context.Context, sources []config.SourceConfig, cls classify.Classifier, applied func()) (Report, error) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	prevSources, prevCls := ix.sources, ix.classifier
	ix.sources, ix.classifier = sources, cls
	rep, err := ix.runLocked(ctx)
	if err != nil {
		ix.sources, ix.classifier = prevSources, prevCls
		return Report{}, err
	}
	if applied != nil {
		applied()
	}
	return rep, nil
}

func (ix *Indexer) runLocked(ctx context.Context) (Report, error) {
	rep, err := ix.sync(ctx)
	ix.lastMu.Lock()
	ix.last = Run{At: time.Now(), Report: rep, Err: err}
	ix.lastMu.Unlock()
	if err != nil {
		return Report{}, err
	}
	if ix.indexed != nil {
		ix.indexed()
	}
	return rep, nil
}

// Last devuelve el último indexado terminado, lo lanzara quien lo lanzara (una
// llamada a Run o el vigilante).
func (ix *Indexer) Last() Run {
	ix.lastMu.Lock()
	defer ix.lastMu.Unlock()
	return ix.last
}

func (ix *Indexer) sync(ctx context.Context) (Report, error) {
	var rep Report
	known, err := ix.store.Indexed(ctx)
	if err != nil {
		return rep, err
	}
	batch, err := ix.store.Begin(ctx)
	if err != nil {
		return rep, err
	}
	defer batch.Rollback()

	seen := map[model.DocKey]bool{}
	var unreadable []model.DocKey // rutas (archivo o carpeta) que no se pudieron leer
	for _, src := range ix.sources {
		visit := func(d model.Document) error {
			key := model.DocKey{Source: d.Source, Path: d.Path}
			seen[key] = true
			c := ix.classifier.Classify(d.Path)
			old, existed := known[key]
			switch {
			// Sin cambios: mismo contenido y mismo Tipo (el Tipo puede cambiar
			// sin tocar el archivo si se editan las reglas de Clasificación).
			case existed && old.Hash == d.Hash && old.Type == c.Type:
				rep.Unchanged++
				return nil
			case existed:
				rep.Modified++
			default:
				rep.Added++
			}
			meta := mdparse.Parse(d.Content, d.Path)
			d.Type, d.SpecID, d.SpecSlug = c.Type, c.SpecID, c.SpecSlug
			d.Title, d.Frontmatter, d.Chunks, d.Links = meta.Title, meta.Frontmatter, meta.Chunks, meta.Links
			return batch.Replace(ctx, d)
		}
		warn := func(rel string, err error) {
			// No poder leer algo no es que se haya borrado: lo indexado bajo
			// esa ruta (el propio archivo, o todo lo que cuelga de una carpeta)
			// se conserva.
			unreadable = append(unreadable, model.DocKey{Source: src.Name, Path: rel})
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("%s: %s: %v", src.Name, rel, err))
		}
		if err := source.Walk(src, visit, warn); err != nil {
			return Report{}, err
		}
	}

	for key := range known {
		if seen[key] || underAny(key, unreadable) {
			continue
		}
		if err := batch.Delete(ctx, key); err != nil {
			return Report{}, err
		}
		rep.Deleted++
	}
	if err := batch.Commit(); err != nil {
		return Report{}, err
	}
	return rep, nil
}

// underAny indica si key es una de las rutas de roots o cuelga de alguna de
// ellas. La ruta "." es la raíz de la Fuente y lo abarca todo.
func underAny(key model.DocKey, roots []model.DocKey) bool {
	for _, r := range roots {
		if r.Source != key.Source {
			continue
		}
		if r.Path == "." || r.Path == key.Path || strings.HasPrefix(key.Path, r.Path+"/") {
			return true
		}
	}
	return false
}
