// Package model contiene los tipos de dominio compartidos. No depende de
// ningún otro paquete del proyecto.
package model

// Document es un archivo Markdown leído de una Fuente.
type Document struct {
	Source  string // nombre de la Fuente
	Path    string // ruta relativa a la Fuente, con "/" como separador
	Content string
	Hash    string // SHA-256 hex del contenido
}

// DocKey identifica un Documento dentro del índice.
type DocKey struct {
	Source string
	Path   string
}

// Hit es un Documento encontrado por una búsqueda.
type Hit struct {
	Source string
	Path   string
	Score  float64
}
