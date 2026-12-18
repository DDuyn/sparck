// Package library es la fachada de la aplicación y su raíz de composición:
// abre un índice, indexa Fuentes de Markdown y busca sobre ellas. La CLI y la
// web solo usan este paquete (ver docs/adr/0003-aplicacion-no-libreria.md).
package library

import (
	"context"
	"fmt"
	"os"
	"sync"

	"github.com/dduyn/sparck/internal/classify"
	"github.com/dduyn/sparck/internal/config"
	"github.com/dduyn/sparck/internal/embedding"
	"github.com/dduyn/sparck/internal/indexer"
	"github.com/dduyn/sparck/internal/model"
	"github.com/dduyn/sparck/internal/render"
	"github.com/dduyn/sparck/internal/retrieval"
	"github.com/dduyn/sparck/internal/store"
	"github.com/dduyn/sparck/internal/tree"
)

// Tipos de configuración y resultado, reexportados para los llamadores.
type (
	Config       = config.Config
	ServerConfig = config.ServerConfig
	IndexConfig  = config.IndexConfig
	SourceConfig = config.SourceConfig
	// ClassifyRule asigna un Tipo a las rutas que casan con un glob.
	ClassifyRule = config.ClassifyRule
	// EmbeddingsConfig configura el Proveedor de embeddings.
	EmbeddingsConfig = config.EmbeddingsConfig
	Result           = model.Hit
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

// ConfigSearch indica dónde buscar el archivo de configuración (ver FindConfig).
type ConfigSearch = config.Search

// ConfigFile es el archivo de configuración en uso (ver FindConfig).
type ConfigFile = config.File

// FindConfig resuelve y carga la configuración: -config, sparck.yaml en la
// carpeta actual y sparck.yaml en la carpeta de usuario, en ese orden. Sin
// ninguno, devuelve los valores por defecto sin Fuentes y el archivo donde se
// creará al primer guardado.
func FindConfig(s ConfigSearch) (Config, ConfigFile, error) { return config.Find(s) }

// SaveConfig escribe cfg en path de forma atómica (archivo temporal y
// renombrado) y crea la carpeta si no existe. Los comentarios del archivo
// anterior se pierden: ConfigHasComments permite avisar antes.
func SaveConfig(path string, cfg Config) error { return config.Save(path, cfg) }

// ConfigHasComments indica si el archivo de configuración de path tiene
// comentarios; un archivo que no existe no los tiene.
func ConfigHasComments(path string) (bool, error) { return config.HasComments(path) }

// IndexReport resume el resultado de indexar.
type IndexReport = indexer.Report

// Library es una biblioteca abierta sobre un índice.
type Library struct {
	store *store.Store

	mu         sync.RWMutex // protege cfg, classifier, searcher y queue, que Reconfigure cambia
	cfg        Config
	classifier classify.Classifier
	injected   bool // el Proveedor vigente viene de WithEmbedder, no de cfg

	searcher *retrieval.Searcher
	queue    *indexer.EmbedQueue // el cálculo de embeddings en segundo plano (nil si no hay embedder)
	indexer  *indexer.Indexer

	watchMu    sync.Mutex
	watchers   []*watcher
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
	embedder, err := newEmbedder(cfg, o)
	if err != nil {
		return nil, err
	}
	cls, err := newClassifier(cfg)
	if err != nil {
		return nil, err
	}
	st, err := store.Open(cfg.Index.Path)
	if err != nil {
		return nil, err
	}
	l := &Library{cfg: cfg, store: st, classifier: cls, injected: o.embedder != nil}
	l.useEmbedder(embedder, cfg.Embeddings.BatchSize)
	// Los Documentos nuevos o modificados tienen Fragmentos sin vector.
	l.indexer = indexer.New(indexStore{st}, cfg.Sources, cls, l.kickEmbeddings)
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
	if q := l.embedQueue(); q != nil {
		q.Shutdown()
	}
	return l.store.Close()
}

// Index sincroniza el índice con el disco, en una única transacción: solo se
// reescriben los Documentos nuevos o modificados (por hash) y se eliminan los
// que ya no existen. Un archivo que no se puede leer genera un aviso, no un
// error, y conserva su versión indexada. Es seguro llamarlo desde varias
// goroutines (p. ej. mientras Watch reindexa): las ejecuciones se serializan.
func (l *Library) Index(ctx context.Context) (IndexReport, error) {
	return l.indexer.Run(ctx)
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
	l.mu.RLock()
	searcher := l.searcher
	l.mu.RUnlock()
	return searcher.Search(ctx, query, f)
}

// Tree devuelve el árbol de navegación: Fuente → Tipo → carpetas → Documento.
// Las Fuentes salen en el orden de la configuración y los Tipos en el de las
// reglas de Clasificación.
func (l *Library) Tree(ctx context.Context) ([]*TreeNode, error) {
	docs, err := l.store.List(ctx)
	if err != nil {
		return nil, err
	}
	names, types := l.view()
	return tree.Build(docs, names, types), nil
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
	names, types := l.view()
	return tree.Specs(docs, names, types), nil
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
	names, types := l.view()
	return tree.Summarize(docs, names, types, recentLimit), nil
}

// view devuelve los nombres de las Fuentes y los Tipos de la configuración
// vigente, que Reconfigure puede cambiar en cualquier momento.
func (l *Library) view() (sources, types []string) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	sources = make([]string, len(l.cfg.Sources))
	for i, s := range l.cfg.Sources {
		sources[i] = s.Name
	}
	return sources, l.classifier.Types()
}

// indexStore adapta el Store de SQLite a lo que necesita el Indexer: su Begin
// devuelve el lote concreto y el Indexer espera su propia interfaz.
type indexStore struct{ *store.Store }

func (s indexStore) Begin(ctx context.Context) (indexer.Batch, error) {
	b, err := s.Store.Begin(ctx)
	if err != nil {
		return nil, err // nunca un *store.Batch nil dentro de la interfaz
	}
	return b, nil
}

// newEmbedder devuelve el Proveedor que pide la configuración, o el que se
// inyecte con WithEmbedder; nil si la semántica está desactivada.
func newEmbedder(cfg Config, o options) (Embedder, error) {
	if o.embedder != nil {
		return o.embedder, nil
	}
	return embedding.New(embedding.Settings{
		Provider: cfg.Embeddings.Provider,
		Endpoint: cfg.Embeddings.Endpoint,
		Model:    cfg.Embeddings.Model,
		APIKey:   os.Getenv(cfg.Embeddings.APIKeyEnv),
		KeyEnv:   cfg.Embeddings.APIKeyEnv,
	})
}

// useEmbedder pone e como Proveedor de la búsqueda y de la cola de embeddings
// (nil: solo texto) y detiene la cola anterior. Los vectores de otro modelo se
// descartan en la primera ronda de la cola nueva; sin Proveedor, enseguida.
func (l *Library) useEmbedder(e Embedder, batchSize int) {
	var q *indexer.EmbedQueue
	if e != nil {
		q = indexer.NewEmbedQueue(e, l.store, batchSize)
	}
	l.mu.Lock()
	old := l.queue
	l.queue, l.searcher = q, retrieval.New(l.store, e)
	l.mu.Unlock()
	if old != nil {
		old.Shutdown()
	}
	if q != nil {
		q.Kick()
	} else if old != nil {
		_ = l.store.DropOtherModels(context.Background(), "")
	}
}

func (l *Library) embedQueue() *indexer.EmbedQueue {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.queue
}

// kickEmbeddings avisa a la cola de que hay Fragmentos nuevos sin vector.
func (l *Library) kickEmbeddings() {
	if q := l.embedQueue(); q != nil {
		q.Kick()
	}
}

// newClassifier construye el clasificador de las reglas de cfg.
func newClassifier(cfg Config) (classify.Classifier, error) {
	rules := make([]classify.Rule, len(cfg.Classify))
	for i, r := range cfg.Classify {
		rules[i] = classify.Rule{Pattern: r.Pattern, Type: r.Type}
	}
	return classify.New(rules)
}

// Reconfigure valida cfg y, si es válida, la aplica sin reiniciar: cambia las
// Fuentes y las reglas de Clasificación y reindexa, de modo que los Documentos
// de las Fuentes nuevas aparecen y los de las quitadas desaparecen del índice.
// El Proveedor sale de cfg (o de WithEmbedder) y se cambia solo si cambió la
// configuración de embeddings o se inyecta uno: la cola anterior se detiene, los
// vectores de otro modelo se invalidan y los nuevos se calculan en segundo
// plano, mientras la búsqueda por texto sigue funcionando. Si cfg no es válida
// devuelve el error y no cambia nada. Se serializa con los
// indexados en curso, igual que Index.
func (l *Library) Reconfigure(ctx context.Context, cfg Config, opts ...Option) (IndexReport, error) {
	cfg = cfg.WithDefaults()
	if err := cfg.Validate(); err != nil {
		return IndexReport{}, err
	}
	cls, err := newClassifier(cfg)
	if err != nil {
		return IndexReport{}, err
	}
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	embedder, err := newEmbedder(cfg, o)
	if err != nil {
		return IndexReport{}, err
	}
	rep, err := l.indexer.Reconfigure(ctx, cfg.Sources, cls, func() {
		l.mu.Lock()
		changed := o.embedder != nil || l.injected || l.cfg.Embeddings != cfg.Embeddings
		l.cfg, l.classifier, l.injected = cfg, cls, o.embedder != nil
		l.mu.Unlock()
		if changed {
			l.useEmbedder(embedder, cfg.Embeddings.BatchSize)
		}
	})
	if err != nil {
		return IndexReport{}, err
	}
	if err := l.rewatch(cfg.Sources); err != nil {
		return rep, fmt.Errorf("watch: %w", err)
	}
	return rep, nil
}
