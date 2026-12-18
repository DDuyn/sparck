package tree

import (
	"slices"
	"strings"

	"github.com/DDuyn-ENC/library/internal/model"
)

// Specs agrupa los Documentos que viven en specs/<id>-<slug>/ por spec. Las
// Fuentes salen en el orden de sourceOrder; dentro de cada una, las specs por
// id (numéricamente si son números: 9 antes que 10) y los artefactos de cada
// spec por Tipo, en el orden de typeOrder, y por ruta. Dos carpetas con el mismo
// id pero distinto slug son dos specs.
func Specs(docs []model.Document, sourceOrder, typeOrder []string) []model.SpecGroup {
	type key struct{ source, id, slug string }
	groups := map[key]*model.SpecGroup{}
	for _, d := range docs {
		if d.SpecID == "" {
			continue
		}
		k := key{d.Source, d.SpecID, d.SpecSlug}
		g := groups[k]
		if g == nil {
			g = &model.SpecGroup{Source: d.Source, ID: d.SpecID, Slug: d.SpecSlug}
			groups[k] = g
		}
		g.Docs = append(g.Docs, model.DocRef{Source: d.Source, Path: d.Path, Type: d.Type, Title: d.Title})
	}

	rank := typeRank(typeOrder)
	sourceRank := map[string]int{}
	for i, s := range sourceOrder {
		sourceRank[s] = i
	}
	out := make([]model.SpecGroup, 0, len(groups))
	for _, g := range groups {
		slices.SortFunc(g.Docs, func(a, b model.DocRef) int {
			if c := rank(a.Type) - rank(b.Type); c != 0 {
				return c
			}
			return compareNames(a.Path, b.Path)
		})
		g.Title = g.Docs[0].Title
		for _, d := range g.Docs {
			if d.Type == "spec" {
				g.Title = d.Title
				break
			}
		}
		out = append(out, *g)
	}
	slices.SortFunc(out, func(a, b model.SpecGroup) int {
		ra, oka := sourceRank[a.Source]
		rb, okb := sourceRank[b.Source]
		switch {
		case oka && okb && ra != rb:
			return ra - rb
		case oka != okb:
			if oka {
				return -1
			}
			return 1
		case a.Source != b.Source:
			return compareNames(a.Source, b.Source)
		}
		if c := compareIDs(a.ID, b.ID); c != 0 {
			return c
		}
		return compareNames(a.Slug, b.Slug)
	})
	return out
}

// typeRank devuelve una función que da la posición de un Tipo en order; los que
// no estén van al final.
func typeRank(order []string) func(string) int {
	pos := map[string]int{}
	for i, t := range order {
		pos[t] = i
	}
	return func(t string) int {
		if p, ok := pos[t]; ok {
			return p
		}
		return len(order)
	}
}

// compareIDs ordena ids de spec: los numéricos por valor (9 < 10 < 100, sin
// importar los ceros a la izquierda) y antes que los que no lo son.
func compareIDs(a, b string) int {
	na, nb := numeric(a), numeric(b)
	switch {
	case na && nb:
		ta, tb := strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0")
		if len(ta) != len(tb) {
			return len(ta) - len(tb)
		}
		if c := strings.Compare(ta, tb); c != 0 {
			return c
		}
		return strings.Compare(a, b)
	case na:
		return -1
	case nb:
		return 1
	}
	return compareNames(a, b)
}

func numeric(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
