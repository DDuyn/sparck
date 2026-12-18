// Package tree construye las vistas de navegación a partir de la lista de
// Documentos: el árbol (Fuente → Tipo → carpetas → Documento), las specs
// agrupadas por id y la vista general con contadores y recientes. Es puro: no
// toca disco ni base de datos.
package tree

import (
	"cmp"
	"path"
	"slices"
	"strings"

	"github.com/DDuyn-ENC/library/internal/model"
)

// Build agrupa los Documentos por Fuente y Tipo y los anida por carpetas. Las
// Fuentes salen en el orden de sourceOrder y los Tipos en el de typeOrder; los
// que no estén en esas listas van después, por orden alfabético. Dentro de cada
// Tipo, las carpetas van antes que los Documentos, y ambos por orden alfabético
// (sin distinguir mayúsculas). Una cadena de carpetas con una sola subcarpeta
// y sin Documentos propios se compacta en una ("a/b/c").
func Build(docs []model.Document, sourceOrder, typeOrder []string) []*model.TreeNode {
	bySource := groupBy(docs, func(d model.Document) string { return d.Source })
	var out []*model.TreeNode
	for _, source := range ordered(bySource, sourceOrder) {
		node := &model.TreeNode{Kind: model.NodeSource, Name: source, Source: source}
		byType := groupBy(bySource[source], func(d model.Document) string { return d.Type })
		for _, typ := range ordered(byType, typeOrder) {
			node.Children = append(node.Children, &model.TreeNode{
				Kind:     model.NodeType,
				Name:     typ,
				Source:   source,
				Children: newDir(byType[typ]).nodes(source),
			})
		}
		out = append(out, node)
	}
	return out
}

func groupBy(docs []model.Document, key func(model.Document) string) map[string][]model.Document {
	m := map[string][]model.Document{}
	for _, d := range docs {
		k := key(d)
		m[k] = append(m[k], d)
	}
	return m
}

// ordered devuelve las claves de m: primero las de preferred que existan, en
// ese orden, y después el resto alfabéticamente.
func ordered[V any](m map[string]V, preferred []string) []string {
	var out []string
	listed := map[string]bool{}
	for _, k := range preferred {
		if _, ok := m[k]; ok && !listed[k] {
			listed[k] = true
			out = append(out, k)
		}
	}
	var rest []string
	for k := range m {
		if !listed[k] {
			rest = append(rest, k)
		}
	}
	slices.SortFunc(rest, compareNames)
	return append(out, rest...)
}

// compareNames ordena sin distinguir mayúsculas y, en empate, de forma estable
// por el texto exacto.
func compareNames(a, b string) int {
	if c := cmp.Compare(strings.ToLower(a), strings.ToLower(b)); c != 0 {
		return c
	}
	return cmp.Compare(a, b)
}

// dir es una carpeta en construcción: sus subcarpetas y los Documentos que
// tiene directamente.
type dir struct {
	dirs map[string]*dir
	docs []model.Document
}

func newDir(docs []model.Document) *dir {
	root := &dir{dirs: map[string]*dir{}}
	for _, d := range docs {
		cur := root
		if folder := path.Dir(d.Path); folder != "." {
			for seg := range strings.SplitSeq(folder, "/") {
				next, ok := cur.dirs[seg]
				if !ok {
					next = &dir{dirs: map[string]*dir{}}
					cur.dirs[seg] = next
				}
				cur = next
			}
		}
		cur.docs = append(cur.docs, d)
	}
	return root
}

// nodes devuelve las subcarpetas y después los Documentos de la carpeta.
func (d *dir) nodes(source string) []*model.TreeNode {
	var out []*model.TreeNode
	names := make([]string, 0, len(d.dirs))
	for name := range d.dirs {
		names = append(names, name)
	}
	slices.SortFunc(names, compareNames)
	for _, name := range names {
		folder := &model.TreeNode{
			Kind:     model.NodeFolder,
			Name:     name,
			Source:   source,
			Children: d.dirs[name].nodes(source),
		}
		for len(folder.Children) == 1 && folder.Children[0].Kind == model.NodeFolder {
			only := folder.Children[0]
			folder.Name += "/" + only.Name
			folder.Children = only.Children
		}
		out = append(out, folder)
	}

	docs := slices.Clone(d.docs)
	slices.SortFunc(docs, func(a, b model.Document) int { return compareNames(a.Path, b.Path) })
	for _, doc := range docs {
		out = append(out, &model.TreeNode{
			Kind:   model.NodeDoc,
			Name:   doc.Title,
			Source: source,
			Path:   doc.Path,
		})
	}
	return out
}
