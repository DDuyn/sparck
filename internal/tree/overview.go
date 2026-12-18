package tree

import (
	"slices"

	"github.com/DDuyn-ENC/library/internal/model"
)

// Summarize resume la biblioteca: por cada Fuente, cuántos Documentos tiene en
// total y por Tipo, y los recent Documentos con el archivo modificado más
// recientemente (los de fecha desconocida no cuentan). Salen todas las Fuentes de sourceOrder, aunque estén vacías,
// y después las que solo aparezcan en docs. Los Tipos van en el orden de
// typeOrder y los que no estén en él, después y alfabéticamente.
func Summarize(docs []model.Document, sourceOrder, typeOrder []string, recent int) model.Overview {
	bySource := groupBy(docs, func(d model.Document) string { return d.Source })
	for _, s := range sourceOrder {
		if _, ok := bySource[s]; !ok {
			bySource[s] = nil
		}
	}

	var ov model.Overview
	for _, name := range ordered(bySource, sourceOrder) {
		sum := model.SourceSummary{Name: name, Docs: len(bySource[name])}
		counts := map[string]int{}
		for _, d := range bySource[name] {
			counts[d.Type]++
		}
		for _, typ := range ordered(counts, typeOrder) {
			sum.Types = append(sum.Types, model.TypeCount{Type: typ, Count: counts[typ]})
		}
		ov.Sources = append(ov.Sources, sum)
	}

	// Los Documentos sin fecha conocida no pueden ser "recientes".
	latest := slices.DeleteFunc(slices.Clone(docs), func(d model.Document) bool { return d.ModTime.IsZero() })
	slices.SortFunc(latest, func(a, b model.Document) int {
		if c := b.ModTime.Compare(a.ModTime); c != 0 {
			return c
		}
		if c := compareNames(a.Source, b.Source); c != 0 {
			return c
		}
		return compareNames(a.Path, b.Path)
	})
	if len(latest) > recent {
		latest = latest[:recent]
	}
	for _, d := range latest {
		ov.Recent = append(ov.Recent, model.Recent{
			DocRef:  model.DocRef{Source: d.Source, Path: d.Path, Type: d.Type, Title: d.Title},
			ModTime: d.ModTime,
		})
	}
	return ov
}
