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

// Hit es un Documento encontrado por una búsqueda.
type Hit struct {
	Source      string
	Path        string
	Score       float64
	Type        string
	Title       string
	SpecID      string
	SpecSlug    string
	Frontmatter map[string]any
}
