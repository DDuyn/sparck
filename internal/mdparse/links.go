package mdparse

import (
	"net/url"
	"path"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

// linkParser reconoce los enlaces igual que el renderizador (GFM), para que lo
// que se indexa como enlace sea lo mismo que se pinta como enlace.
var linkParser = goldmark.New(goldmark.WithExtensions(extension.GFM)).Parser()

// ResolveLink resuelve un enlace relativo a un .md de la misma Fuente y devuelve
// la ruta del Documento destino (relativa a la Fuente) y el enlace ya parseado
// (para conservar su ancla y su query). No resuelve los enlaces externos, los
// que solo llevan ancla, los que no apuntan a un .md ni los que salen de la
// Fuente (no hay Documento al que enlazar).
func ResolveLink(dest, docPath string) (target string, u *url.URL, ok bool) {
	u, err := url.Parse(dest)
	if err != nil || u.Scheme != "" || u.Host != "" || u.Path == "" {
		return "", nil, false
	}
	if !strings.HasSuffix(strings.ToLower(u.Path), ".md") {
		return "", nil, false
	}
	if rooted, isRooted := strings.CutPrefix(u.Path, "/"); isRooted {
		target = path.Clean(rooted) // desde la raíz de la Fuente
	} else {
		target = path.Join(path.Dir(docPath), u.Path)
	}
	if target == "." || target == ".." || strings.HasPrefix(target, "../") {
		return "", nil, false
	}
	return target, u, true
}

// links devuelve las rutas de los .md de la misma Fuente a los que enlaza el
// cuerpo (sin frontmatter) del Documento docPath, sin repetir y ordenadas. Solo
// cuentan los enlaces de verdad: ni imágenes ni lo que esté dentro de código.
// Un enlace al propio Documento no cuenta.
func links(body, docPath string) []string {
	doc := linkParser.Parse(text.NewReader([]byte(body)))
	seen := map[string]bool{}
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if link, ok := n.(*ast.Link); ok && entering {
			if target, _, ok := ResolveLink(string(link.Destination), docPath); ok && target != docPath {
				seen[target] = true
			}
		}
		return ast.WalkContinue, nil
	})
	out := make([]string, 0, len(seen))
	for target := range seen {
		out = append(out, target)
	}
	slices.Sort(out)
	return out
}
