// Package library es la fachada pública: abre un índice, indexa Fuentes de
// Markdown y busca sobre ellas. La CLI y la web solo usan este paquete.
package library

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"

	"path"

	"github.com/DDuyn-ENC/library/internal/classify"
	"github.com/DDuyn-ENC/library/internal/config"
	"github.com/DDuyn-ENC/library/internal/embed"
	"github.com/DDuyn-ENC/library/internal/indexer"
	"github.com/DDuyn-ENC/library/internal/mdparse"
	"github.com/DDuyn-ENC/library/internal/model"
	"github.com/DDuyn-ENC/library/internal/render"
	"github.com/DDuyn-ENC/library/internal/search"
	"github.com/DDuyn-ENC/library/internal/source"
	"github.com/DDuyn-ENC/library/internal/store"
	"github.com/DDuyn-ENC/library/internal/tree"
)

// Tipos de configuración y resultado, reexportados para los llamadores.
type (
	Config       = config.Config
	ServerConfig = config.ServerConfig
	IndexConfig  = config.IndexConfig
	SourceConfig = config.SourceConfig
	// ClassifyRule asigna un Tipo a las rutas que casan con un glob.
	ClassifyRule = config.ClassifyRule
	Result       = model.Hit
	// Span es un tramo de un snippet: contexto o término coincidente.
	Span = model.Span
	// TreeNode es un nodo del árbol de navegación (ver Tree).
	TreeNode = model.TreeNode
	// TOCEntry es una entrada del índice de contenidos de un Documento.
	TOCEntry = model.TOCEntry
	// DocRef identifica un Documento y lo describe lo justo para enlazarlo.
	DocRef = model.DocRef
	// SpecGroup agrupa los Documentos de una spec (ver Specs).
	SpecGroup = model.SpecGroup
	// Overview es la vista general de la biblioteca (ver Overview).
	Overview = model.Overview
	// SourceSummary resume una Fuente: Documentos totales y por Tipo.
	SourceSummary = model.SourceSummary
	// TypeCount es el nº de Documentos de un Tipo.
	TypeCount = model.TypeCount
	// Recent es un Documento con la fecha de modificación de su archivo.
	Recent = model.Recent
)

// Tipos de nodo del árbol de navegación.
const (
	NodeSource = model.NodeSource
	NodeType   = model.NodeType
	NodeFolder = model.NodeFolder
	NodeDoc    = model.NodeDoc
)

// DocRoute es la ruta de la app que muestra un Documento (/doc/<Fuente>/<ruta>,
// escapada), para quien necesite enlazar a él.
func DocRoute(source, relPath string) string { return model.DocRoute(source, relPath) }

// ErrNotFound se devuelve cuando el Documento pedido no está en el índice.
var ErrNotFound = model.ErrNotFound

// Document es un Documento listo para mostrar: metadatos, HTML renderizado e
// índice de contenidos.
type Document struct {
	Source      string
	Path        string
	Type        string
	Title       string
	SpecID      string
	SpecSlug    string
	Frontmatter map[string]any // vacío si no hay
	HTML        string         // cuerpo renderizado, sin el frontmatter; no incluye HTML crudo del Markdown
	TOC         []TOCEntry
	Backlinks   []DocRef // Documentos de la misma Fuente que enlazan a este, por ruta
}

// Filter acota una búsqueda; se combinan todos los que se pasen (AND).
type Filter func(*model.Filters)

// Source limita la búsqueda a una Fuente.
func Source(name string) Filter { return func(f *model.Filters) { f.Source = name } }

// OfType limita la búsqueda a un Tipo de Documento (p. ej. "spec").
func OfType(typ string) Filter { return func(f *model.Filters) { f.Type = typ } }

// Spec limita la búsqueda a los Documentos de una spec, por su id tal como
// aparece en la carpeta (p. ej. "001").
func Spec(id string) Filter { return func(f *model.Filters) { f.SpecID = id } }

// LoadConfig lee un library.yaml (ver config.Load).
func LoadConfig(path string) (Config, error) { return config.Load(path) }

// IndexReport resume el resultado de indexar.
type IndexReport struct {
	Added     int      // documentos nuevos
	Modified  int      // documentos cuyo contenido cambió
	Deleted   int      // documentos que ya no existen en disco
	Unchanged int      // documentos idénticos, no reprocesados
	Warnings  []string // archivos que no se pudieron indexar
}

// Library es una biblioteca abierta sobre un índice.
type Library struct {
	cfg        Config
	store      *store.Store
	classifier classify.Classifier
	embedder   Embedder            // nil si la búsqueda semántica está desactivada
	queue      *indexer.EmbedQueue // el cálculo de embeddings en segundo plano (nil si no hay embedder)

	watchMu    sync.Mutex
	watchStops []func() // detienen cada Watch activo y esperan a que termine
}

// Open valida la configuración y abre (o crea) el índice. Si hay un Proveedor
// de embeddings (por la configuración o por WithEmbedder), arranca el cálculo en
// segundo plano; Close lo detiene.
func Open(cfg Config, opts ...Option) (*Library, error) {
	cfg = cfg.WithDefaults()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	embedder := o.embedder
	if embedder == nil {
		var err error
		embedder, err = embed.New(embed.Settings{
			Provider: cfg.Embeddings.Provider,
			Endpoint: cfg.Embeddings.Endpoint,
			Model:    cfg.Embeddings.Model,
			APIKey:   os.Getenv(cfg.Embeddings.APIKeyEnv),
			KeyEnv:   cfg.Embeddings.APIKeyEnv,
		})
		if err != nil {
			return nil, err
		}
	}
	rules := make([]classify.Rule, len(cfg.Classify))
	for i, r := range cfg.Classify {
		rules[i] = classify.Rule{Pattern: r.Pattern, Type: r.Type}
	}
	cls, err := classify.New(rules)
	if err != nil {
		return nil, err
	}
	st, err := store.Open(cfg.Index.Path)
	if err != nil {
		return nil, err
	}
	l := &Library{cfg: cfg, store: st, classifier: cls, embedder: embedder}
	if embedder != nil {
		l.queue = indexer.NewEmbedQueue(embedder, st, cfg.Embeddings.BatchSize)
	}
	return l, nil
}

// Close detiene el cálculo de embeddings, si lo hay, y libera el índice.
func (l *Library) Close() error {
	l.watchMu.Lock()
	stops := l.watchStops
	l.watchStops = nil
	l.watchMu.Unlock()
	for _, stop := range stops {
		stop()
	}
	if l.queue != nil {
		l.queue.Shutdown()
	}
	return l.store.Close()
}

// Index sincroniza el índice con el disco, en una única transacción: solo se
// reescriben los Documentos nuevos o modificados (por hash) y se eliminan los
// que ya no existen. Un archivo que no se puede leer genera un aviso, no un
// error, y conserva su versión indexada.
func (l *Library) Index(ctx context.Context) (IndexReport, error) {
	var rep IndexReport
	known, err := l.store.Indexed(ctx)
	if err != nil {
		return rep, err
	}
	batch, err := l.store.Begin(ctx)
	if err != nil {
		return rep, err
	}
	defer batch.Rollback()

	seen := map[model.DocKey]bool{}
	var unreadable []model.DocKey // rutas (archivo o carpeta) que no se pudieron leer
	for _, src := range l.cfg.Sources {
		visit := func(d model.Document) error {
			key := model.DocKey{Source: d.Source, Path: d.Path}
			seen[key] = true
			c := l.classifier.Classify(d.Path)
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
			meta := mdparse.Parse(d.Content, path.Base(d.Path))
			d.Type, d.SpecID, d.SpecSlug = c.Type, c.SpecID, c.SpecSlug
			d.Title, d.Frontmatter, d.Chunks = meta.Title, meta.Frontmatter, meta.Chunks
			d.Links = render.Links(d.Content, d.Path)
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
			return IndexReport{}, err
		}
	}

	for key := range known {
		if seen[key] || underAny(key, unreadable) {
			continue
		}
		if err := batch.Delete(ctx, key); err != nil {
			return IndexReport{}, err
		}
		rep.Deleted++
	}
	if err := batch.Commit(); err != nil {
		return IndexReport{}, err
	}
	if l.queue != nil {
		l.queue.Kick() // los Documentos nuevos o modificados tienen Fragmentos sin vector
	}
	return rep, nil
}

// Search busca y devuelve, del más relevante al menos, los Documentos que
// cumplen todos los filtros. Cada Documento aparece una vez, representado por
// su mejor Fragmento (con su breadcrumb, su ancla y un snippet).
//
// Siempre busca por texto (sin distinguir mayúsculas ni tildes). Si hay un
// Proveedor de embeddings y vectores calculados, añade los Fragmentos más
// parecidos por significado y fusiona ambas listas (top 50 de cada una, RRF),
// de modo que encuentra Documentos aunque no compartan palabras con la
// consulta. Si la semántica no está disponible (sin Proveedor, sin vectores,
// Proveedor caído) la búsqueda es solo de texto, sin error.
func (l *Library) Search(ctx context.Context, query string, filters ...Filter) ([]Result, error) {
	var f model.Filters
	for _, apply := range filters {
		apply(&f)
	}
	text, err := l.store.SearchChunks(ctx, query, f)
	if err != nil {
		return nil, err
	}
	if l.embedder == nil || strings.TrimSpace(query) == "" {
		return search.GroupByDocument(text), nil
	}
	semantic := l.semanticHits(ctx, query, f)
	if len(semantic) == 0 {
		return search.GroupByDocument(text), nil
	}
	if len(text) > searchCandidates {
		text = text[:searchCandidates]
	}
	return search.GroupByDocument(search.Fuse(text, semantic)), nil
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

// Tree devuelve el árbol de navegación: Fuente → Tipo → carpetas → Documento.
// Las Fuentes salen en el orden de la configuración y los Tipos en el de las
// reglas de Clasificación.
func (l *Library) Tree(ctx context.Context) ([]*TreeNode, error) {
	docs, err := l.store.List(ctx)
	if err != nil {
		return nil, err
	}
	return tree.Build(docs, l.sourceNames(), l.classifier.Types()), nil
}

// Doc devuelve un Documento con su Markdown renderizado y su índice de
// contenidos, o ErrNotFound si no está indexado.
func (l *Library) Doc(ctx context.Context, source, relPath string) (Document, error) {
	d, err := l.store.Get(ctx, model.DocKey{Source: source, Path: relPath})
	if err != nil {
		return Document{}, err
	}
	res, err := render.Render(d.Content, d.Source, d.Path)
	if err != nil {
		return Document{}, fmt.Errorf("render %s:%s: %w", source, relPath, err)
	}
	backlinks, err := l.store.Backlinks(ctx, model.DocKey{Source: source, Path: relPath})
	if err != nil {
		return Document{}, err
	}
	return Document{
		Backlinks:   backlinks,
		Source:      d.Source,
		Path:        d.Path,
		Type:        d.Type,
		Title:       d.Title,
		SpecID:      d.SpecID,
		SpecSlug:    d.SpecSlug,
		Frontmatter: d.Frontmatter,
		HTML:        res.HTML,
		TOC:         res.TOC,
	}, nil
}

// Specs devuelve las specs de la biblioteca (los Documentos que viven en
// specs/<id>-<slug>/), cada una con sus artefactos: spec, plan, tareas… Salen
// por Fuente, en el orden de la configuración, y por id.
func (l *Library) Specs(ctx context.Context) ([]SpecGroup, error) {
	docs, err := l.store.List(ctx)
	if err != nil {
		return nil, err
	}
	return tree.Specs(docs, l.sourceNames(), l.classifier.Types()), nil
}

// recentLimit es el nº de Documentos recientes que incluye Overview.
const recentLimit = 10

// Overview devuelve la vista general: por cada Fuente configurada, sus
// Documentos por Tipo, y los últimos Documentos modificados.
func (l *Library) Overview(ctx context.Context) (Overview, error) {
	docs, err := l.store.List(ctx)
	if err != nil {
		return Overview{}, err
	}
	return tree.Summarize(docs, l.sourceNames(), l.classifier.Types(), recentLimit), nil
}

func (l *Library) sourceNames() []string {
	names := make([]string, len(l.cfg.Sources))
	for i, s := range l.cfg.Sources {
		names[i] = s.Name
	}
	return names
}
