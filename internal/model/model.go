// Package model contiene los tipos de dominio compartidos. No depende de
// ningún otro paquete del proyecto.
package model

import (
	"errors"
	"net/url"
	"time"
)

// ErrNotFound indica que el Documento pedido no está en el índice.
var ErrNotFound = errors.New("not found")

// Document es un archivo Markdown de una Fuente, con sus metadatos.
type Document struct {
	Source  string // nombre de la Fuente
	Path    string // ruta relativa a la Fuente, con "/" como separador
	Content string
	Hash    string // SHA-256 hex del contenido

	Type        string         // Tipo según las reglas de Clasificación
	Title       string         // frontmatter title, primer H1 o nombre del archivo
	SpecID      string         // id de spec si vive en specs/<id>-<slug>/
	SpecSlug    string         // slug de spec
	Frontmatter map[string]any // frontmatter YAML (vacío si no hay)
	Chunks      []Chunk        // Fragmentos del Documento, en orden
	Links       []string       // rutas (en la misma Fuente) de los .md a los que enlaza, sin repetir
	ModTime     time.Time      // última modificación del archivo
}

// Chunk (Fragmento) es una porción de un Documento: la unidad que indexa y
// devuelve la búsqueda. Corresponde a una sección delimitada por encabezados
// H1–H3 (o a un trozo de ella si es muy larga).
type Chunk struct {
	Ord        int    // posición dentro del Documento, desde 0
	Breadcrumb string // ruta de encabezados, p. ej. "Constitución › Principios"; vacío antes del primer encabezado
	Anchor     string // id del encabezado de la sección, para saltar a ella; vacío antes del primer encabezado
	Content    string // texto de la sección, sin la línea del encabezado
	Tokens     int    // estimación del nº de tokens de Content
}

// DocKey identifica un Documento dentro del índice.
type DocKey struct {
	Source string
	Path   string
}

// Indexed es lo que el índice recuerda de un Documento, para decidir si hay
// que reprocesarlo.
type Indexed struct {
	Hash string
	Type string
}

// Filters acota una búsqueda. Un campo vacío no filtra.
type Filters struct {
	Source string
	Type   string
	SpecID string
}

// Marcas que el índice pone alrededor de los términos coincidentes en un
// snippet sin procesar. Son caracteres de control, que no aparecen en prosa.
const (
	MatchStart = "\x02"
	MatchEnd   = "\x03"
)

// Span es un tramo de un snippet: texto de contexto o término coincidente.
type Span struct {
	Text  string
	Match bool
}

// Hit es un Documento encontrado por una búsqueda, representado por su mejor
// Fragmento.
type Hit struct {
	Source      string
	Path        string
	Score       float64
	Type        string
	Title       string
	SpecID      string
	SpecSlug    string
	Frontmatter map[string]any

	Breadcrumb string // ruta de encabezados del mejor Fragmento
	Anchor     string // ancla de la sección del mejor Fragmento
	Snippet    []Span // extracto del mejor Fragmento con las coincidencias marcadas
}

// ChunkHit es un Fragmento encontrado por el índice, antes de agrupar por
// Documento. RawSnippet lleva las marcas MatchStart/MatchEnd (si hay
// coincidencias de texto; un resultado semántico trae el arranque del
// Fragmento sin marcas).
type ChunkHit struct {
	ChunkID    int64
	Hit        Hit
	RawSnippet string
}

// Passage es un Fragmento con su texto completo y lo necesario para citarlo: lo
// que se le da a un modelo para que responda.
type Passage struct {
	Source     string
	Path       string
	Title      string
	Breadcrumb string
	Anchor     string
	Content    string
}

// SavedTurn es una pregunta guardada de una conversación y su Respuesta.
type SavedTurn struct {
	Question string // como se escribió
	Reply    string // el texto del modelo del que sale la Respuesta
	Asked    time.Time
	Passages []Passage // Fragmentos consultados, sin su contenido
}

// ConversationSummary es una conversación guardada tal como se lista.
type ConversationSummary struct {
	Number    int64
	Question  string    // la primera que tuvo Respuesta
	LastAsked time.Time // cuándo tuvo la última
}

// ChunkVector es el embedding de un Fragmento.
type ChunkVector struct {
	ChunkID int64
	Vector  []float32
}

// ChunkEmbedding es el vector calculado para un Fragmento, junto con el
// Fragmento tal como se leyó: al guardarlo se comprueba que no haya cambiado
// mientras el Proveedor calculaba.
type ChunkEmbedding struct {
	Chunk  PendingChunk
	Vector []float32
}

// PendingChunk es un Fragmento que aún no tiene embedding, con lo necesario
// para construir el texto que se embebe.
type PendingChunk struct {
	ID         int64
	Title      string // título del Documento
	Breadcrumb string
	Content    string
}

// DocRoute es la ruta de la app que muestra un Documento: /doc/<Fuente>/<ruta>,
// con cada parte escapada. La usan quien enlaza a Documentos (árbol,
// renderizador) y quien los sirve (web), para que no puedan divergir.
func DocRoute(source, path string) string {
	return (&url.URL{Path: "/doc/" + source + "/" + path}).EscapedPath()
}

// TOCEntry es una entrada del índice de contenidos de un Documento.
type TOCEntry struct {
	Level int    // nivel del encabezado, 1–6
	Text  string // texto plano del encabezado
	ID    string // id del encabezado en el HTML renderizado
}

// NodeKind es el tipo de un nodo del árbol de navegación.
type NodeKind string

// Tipos de nodo, de fuera adentro: Fuente → Tipo → carpetas → Documento.
const (
	NodeSource NodeKind = "source"
	NodeType   NodeKind = "type"
	NodeFolder NodeKind = "folder"
	NodeDoc    NodeKind = "doc"
)

// TreeNode es un nodo del árbol de navegación.
type TreeNode struct {
	Kind     NodeKind
	Name     string // Fuente, Tipo, carpeta (a/b/c si se compactó una cadena) o título del Documento
	Source   string // Fuente a la que pertenece
	Path     string // ruta relativa del Documento (solo NodeDoc)
	Children []*TreeNode
}

// DocRef identifica un Documento y lo describe lo justo para enlazarlo.
type DocRef struct {
	Source string
	Path   string
	Type   string
	Title  string
}

// SpecGroup agrupa los Documentos de una spec (specs/<id>-<slug>/...): su spec,
// su plan, sus tareas y demás artefactos.
type SpecGroup struct {
	Source string
	ID     string
	Slug   string
	Title  string   // el de su documento de Tipo "spec"; si no hay, el del primer artefacto
	Docs   []DocRef // por orden de Tipo (el de las reglas de Clasificación) y ruta
}

// TypeCount es el nº de Documentos de un Tipo.
type TypeCount struct {
	Type  string
	Count int
}

// SourceSummary resume una Fuente: cuántos Documentos tiene, por Tipo.
type SourceSummary struct {
	Name  string
	Docs  int
	Types []TypeCount
}

// Recent es un Documento con la fecha de modificación de su archivo.
type Recent struct {
	DocRef
	ModTime time.Time
}

// Overview es la vista general de la biblioteca: sus Fuentes y lo último que
// se ha modificado.
type Overview struct {
	Sources []SourceSummary
	Recent  []Recent
}
