// Package model contiene los tipos de dominio compartidos. No depende de
// ningún otro paquete del proyecto.
package model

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
// Documento. RawSnippet lleva las marcas MatchStart/MatchEnd.
type ChunkHit struct {
	Hit        Hit
	RawSnippet string
}
