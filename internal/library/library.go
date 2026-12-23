// Package library es la fachada de la aplicación y su raíz de composición:
// abre un índice, indexa Fuentes de Markdown y busca sobre ellas. La CLI y la
// web solo usan este paquete (ver docs/adr/0003-aplicacion-no-libreria.md).
package library

import (
	"context"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"sync"

	"github.com/dduyn/sparck/internal/classify"
	"github.com/dduyn/sparck/internal/config"
	"github.com/dduyn/sparck/internal/embedding"
	"github.com/dduyn/sparck/internal/indexer"
	"github.com/dduyn/sparck/internal/librarian"
	"github.com/dduyn/sparck/internal/model"
	"github.com/dduyn/sparck/internal/provider"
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
	// LibrarianConfig configura el Proveedor del Bibliotecario.
	LibrarianConfig = config.LibrarianConfig
	Result          = model.Hit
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

// ResolveUserDir devuelve la carpeta de usuario de Sparck (override, o la del
// sistema si está vacío): de ella salen el sparck.yaml por defecto y las
// Credenciales.
func ResolveUserDir(override string) (string, error) { return config.ResolveUserDir(override) }

// CredentialsPath es el credentials.json de la carpeta de usuario userDir.
func CredentialsPath(userDir string) string {
	return filepath.Join(userDir, config.CredentialsFileName)
}

// SaveConfig escribe cfg en path de forma atómica (archivo temporal y
// renombrado) y crea la carpeta si no existe. Los comentarios del archivo
// anterior se pierden: ConfigHasComments permite avisar antes.
func SaveConfig(path string, cfg Config) error { return config.Save(path, cfg) }

// ConfigHasComments indica si el archivo de configuración de path tiene
// comentarios; un archivo que no existe no los tiene.
func ConfigHasComments(path string) (bool, error) { return config.HasComments(path) }

// IndexReport resume el resultado de indexar.
type IndexReport = indexer.Report

// conversationsFile guarda las conversaciones, en la carpeta del índice.
const conversationsFile = "conversations.db"

// Library es una biblioteca abierta sobre un índice.
type Library struct {
	store         *store.Store
	conversations *store.Conversations // nil si no se ha podido abrir

	mu         sync.RWMutex // protege cfg y classifier, la vista que usan Tree, Specs y Overview
	cfg        Config
	classifier classify.Classifier
	credsPath  string
	getenv     func(string) string

	librarian provider.Settings // ajustes resueltos del Bibliotecario vigente; protegido por mu

	searcher *retrieval.Searcher
	asker    *librarian.Librarian
	engine   *indexer.Engine // indexado, Proveedor y vigilantes: aplica las configuraciones
}

// Open valida la configuración y abre (o crea) el índice. Si hay un Proveedor
// de embeddings (por la configuración o por WithEmbedder), arranca el cálculo en
// segundo plano; Close lo detiene.
func Open(cfg Config, opts ...Option) (*Library, error) {
	cfg = cfg.WithDefaults()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	o := collect(opts)
	credsPath := credentialsPath(o)
	embeddings, err := newProvider(cfg, o, credsPath, o.env())
	if err != nil {
		return nil, err
	}
	librarianCfg, err := librarianSettings(cfg.Librarian, provider.Keys{CredentialsPath: credsPath, Getenv: o.env()})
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
	eng, err := indexer.NewEngine(context.Background(), engineStore{st}, indexer.Settings{
		Sources: cfg.Sources, Classifier: cls, Provider: embeddings,
	})
	if err != nil {
		st.Close()
		return nil, err
	}
	searcher := retrieval.New(st, func() retrieval.Embedder { return eng.Embedder() })
	// Sin historial se busca y se responde igual.
	var history librarian.History // nunca un puntero nil dentro de la interfaz
	conversations, err := store.OpenConversations(filepath.Join(filepath.Dir(cfg.Index.Path), conversationsFile))
	if err != nil {
		log.Printf("library: conversations will not be saved: %v", err)
	} else {
		history = conversations
		// Por si un borrado anterior no llegó a limpiar el archivo.
		if err := conversations.Purge(context.Background()); err != nil {
			log.Printf("library: cleaning the conversations file: %v", err)
		}
	}
	return &Library{conversations: conversations, cfg: cfg, store: st, classifier: cls, credsPath: credsPath, getenv: o.env(), librarian: librarianCfg, searcher: searcher, asker: librarian.New(searcher, history, o.silence), engine: eng}, nil
}

// Close detiene el cálculo de embeddings, si lo hay, y libera el índice.
func (l *Library) Close() error {
	l.engine.Close()
	var err error
	if l.conversations != nil {
		err = l.conversations.Close()
	}
	return errors.Join(err, l.store.Close())
}

// Index sincroniza el índice con el disco, en una única transacción: solo se
// reescriben los Documentos nuevos o modificados (por hash) y se eliminan los
// que ya no existen. Un archivo que no se puede leer genera un aviso, no un
// error, y conserva su versión indexada. Es seguro llamarlo desde varias
// goroutines (p. ej. mientras Watch reindexa): las ejecuciones se serializan.
func (l *Library) Index(ctx context.Context) (IndexReport, error) {
	return l.engine.Run(ctx)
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
	return l.searcher.Search(ctx, query, f)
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

// engineStore adapta el Store de SQLite a lo que necesita el Engine: su Begin
// devuelve el lote concreto y el Indexer espera su propia interfaz.
type engineStore struct{ *store.Store }

func (s engineStore) Begin(ctx context.Context) (indexer.Batch, error) {
	b, err := s.Store.Begin(ctx)
	if err != nil {
		return nil, err // nunca un *store.Batch nil dentro de la interfaz
	}
	return b, nil
}

// newProvider devuelve el Proveedor que pide la configuración, con sus ajustes
// resueltos, o el que se inyecte con WithEmbedder; sin Embedder si la semántica
// está desactivada.
func newProvider(cfg Config, o options, credsPath string, getenv func(string) string) (indexer.Provider, error) {
	if o.embedder != nil {
		return indexer.Provider{Embedder: o.embedder, BatchSize: cfg.Embeddings.BatchSize, Injected: true}, nil
	}
	keys := provider.Keys{CredentialsPath: credsPath, Getenv: getenv}
	s, err := keys.Validate("", embeddingsRequest(cfg.Embeddings, ""))
	if err != nil {
		return indexer.Provider{}, err
	}
	return providerFrom(cfg, s)
}

// providerFrom construye el Proveedor de unos ajustes ya resueltos y validados.
func providerFrom(cfg Config, s provider.Settings) (indexer.Provider, error) {
	e, err := embedding.New(s)
	if err != nil {
		return indexer.Provider{}, err
	}
	return indexer.Provider{Embedder: e, Resolved: s, BatchSize: cfg.Embeddings.BatchSize}, nil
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
// El Proveedor sale de cfg (o de WithEmbedder) y se cambia solo si cambiaron sus
// ajustes resueltos (Adaptador, endpoint, modelo y clave efectiva) o se inyecta
// uno; la búsqueda y la cola pasan al nuevo a la vez, y si el cambio falla siguen
// ambas con el anterior: la cola anterior se detiene, los
// vectores de otro modelo se invalidan y los nuevos se calculan en segundo
// plano, mientras la búsqueda por texto sigue funcionando. Si cfg no es válida
// devuelve el error y no cambia nada. Se serializa con los indexados en curso,
// igual que Index. Si la configuración ya se aplicó pero no se pudo vigilar las
// Fuentes nuevas o descartar los vectores viejos, devuelve el informe y ese
// error.
func (l *Library) Reconfigure(ctx context.Context, cfg Config, opts ...Option) (IndexReport, error) {
	cfg = cfg.WithDefaults()
	if err := cfg.Validate(); err != nil {
		return IndexReport{}, err
	}
	cls, err := newClassifier(cfg)
	if err != nil {
		return IndexReport{}, err
	}
	o := collect(opts)
	embeddings, err := newProvider(cfg, o, l.credsPath, l.getenv)
	if err != nil {
		return IndexReport{}, err
	}
	librarian, err := librarianSettings(cfg.Librarian, l.keys())
	if err != nil {
		return IndexReport{}, err
	}
	return l.reconfigure(ctx, cfg, cls, embeddings, librarian)
}

// reconfigure aplica una configuración ya validada con su clasificador y su
// Proveedor ya construidos.
func (l *Library) reconfigure(ctx context.Context, cfg Config, cls classify.Classifier, embeddings indexer.Provider, librarian provider.Settings) (IndexReport, error) {
	return l.engine.Reconfigure(ctx, indexer.Settings{
		Sources: cfg.Sources, Classifier: cls, Provider: embeddings,
		Applied: func() {
			l.mu.Lock()
			l.cfg, l.classifier, l.librarian = cfg, cls, librarian
			l.mu.Unlock()
		},
	})
}

// Watch vigila las Fuentes y reindexa de forma incremental cuando cambian
// archivos Markdown (creados, editados, borrados, también en carpetas nuevas).
// Devuelve en cuanto el vigilante está activo y sigue en segundo plano hasta que
// ctx se cancela o se cierra la biblioteca. Si Reconfigure cambia las Fuentes,
// el vigilante sigue a las nuevas y deja las quitadas. Un fallo al reindexar no
// detiene la vigilancia: el siguiente cambio lo reintenta. El resultado de cada
// reindexado (informe, avisos o error) se consulta en Status().LastIndex.
func (l *Library) Watch(ctx context.Context) error { return l.engine.Watch(ctx) }
