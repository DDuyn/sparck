// Package render convierte el Markdown de un Documento en HTML. Es puro: no
// toca disco ni base de datos.
package render

import (
	"bytes"
	"net/url"
	"path"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"

	"github.com/DDuyn-ENC/library/internal/mdparse"
	"github.com/DDuyn-ENC/library/internal/model"
)

// maxTOCLevel es el nivel de encabezado más profundo que entra en el índice de
// contenidos.
const maxTOCLevel = 4

// markdown se construye una vez: es seguro para uso concurrente. No se activa
// el HTML crudo: lo que el Markdown trae como <script> u otras etiquetas se
// omite, y goldmark descarta además los enlaces javascript:.
var markdown = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
	goldmark.WithParserOptions(parser.WithAutoHeadingID()),
)

// Result es un Documento renderizado.
type Result struct {
	HTML string
	TOC  []model.TOCEntry
}

// Render convierte content (el archivo completo, frontmatter incluido) en HTML.
// source y docPath sitúan el Documento para resolver sus enlaces relativos a
// otros .md, que se reescriben a rutas de la app. Los ids de los encabezados
// salen del mismo generador que las anclas de los Fragmentos.
func Render(content, source, docPath string) (Result, error) {
	_, body := mdparse.SplitFrontmatter(content)
	src := []byte(body)

	ctx := parser.NewContext(parser.WithIDs(headingIDs{mdparse.NewAnchors()}))
	doc := markdown.Parser().Parse(text.NewReader(src), parser.WithContext(ctx))

	var toc []model.TOCEntry
	err := ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.Heading:
			if n.Level <= maxTOCLevel {
				id, _ := n.AttributeString("id")
				idBytes, _ := id.([]byte)
				toc = append(toc, model.TOCEntry{
					Level: n.Level,
					Text:  mdparse.PlainText(rawLine(n, src)),
					ID:    string(idBytes),
				})
			}
		case *ast.Link:
			if dest, ok := rewriteLink(string(n.Destination), source, docPath); ok {
				n.Destination = []byte(dest)
			}
		}
		return ast.WalkContinue, nil
	})
	if err != nil {
		return Result{}, err
	}

	var buf bytes.Buffer
	if err := markdown.Renderer().Render(&buf, src, doc); err != nil {
		return Result{}, err
	}
	return Result{HTML: buf.String(), TOC: toc}, nil
}

// rawLine es el texto del encabezado tal como está escrito, con sus marcas
// inline: lo mismo que goldmark entrega al generador de ids.
func rawLine(h *ast.Heading, src []byte) string {
	n := h.Lines().Len()
	if n == 0 {
		return ""
	}
	last := h.Lines().At(n - 1)
	return string(last.Value(src))
}

// headingIDs adapta el generador de anclas de mdparse a la interfaz de ids de
// goldmark.
type headingIDs struct{ anchors *mdparse.Anchors }

func (h headingIDs) Generate(value []byte, _ ast.NodeKind) []byte {
	return []byte(h.anchors.Next(string(value)))
}

func (h headingIDs) Put(value []byte) { h.anchors.Reserve(string(value)) }

// rewriteLink convierte un enlace relativo a un .md de la misma Fuente en la
// ruta de la app que lo muestra, conservando el ancla (#...). Deja intactos los
// enlaces externos, los que solo llevan ancla, los que no apuntan a un .md y
// los que salen de la Fuente (no hay Documento al que enlazar).
func rewriteLink(dest, source, docPath string) (string, bool) {
	u, err := url.Parse(dest)
	if err != nil || u.Scheme != "" || u.Host != "" || u.Path == "" {
		return "", false
	}
	if !strings.HasSuffix(strings.ToLower(u.Path), ".md") {
		return "", false
	}
	var target string
	if strings.HasPrefix(u.Path, "/") {
		target = path.Clean(strings.TrimPrefix(u.Path, "/")) // desde la raíz de la Fuente
	} else {
		target = path.Join(path.Dir(docPath), u.Path)
	}
	if target == "." || target == ".." || strings.HasPrefix(target, "../") {
		return "", false
	}
	route := model.DocRoute(source, target) // ya escapada
	if u.RawQuery != "" {
		route += "?" + u.RawQuery
	}
	return route + (&url.URL{Fragment: u.Fragment}).String(), true // "" o "#ancla" escapada
}
