package render

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// citationRef reconoce una referencia a Fragmentos («[2]», «[1, 3]»). Traga
// también el destino que algunos modelos le añaden, «(…)», que no es suyo.
var citationRef = regexp.MustCompile(`^\[(\d+(?:\s*,\s*\d+)*)\](?:\([^)]*\))?`)

// plainLanguage es un nombre de lenguaje que se pinta tal como está escrito: sin
// entidades ni escapes que goldmark decodifique después.
var plainLanguage = regexp.MustCompile(`^[A-Za-z0-9_+.#-]*(\s|$)`)

var kindCitation = ast.NewNodeKind("Citation")

type citation struct {
	ast.BaseInline
	numbers []int
}

func (c *citation) Kind() ast.NodeKind         { return kindCitation }
func (c *citation) Dump(src []byte, level int) { ast.DumpHelper(c, src, level, nil, nil) }

// citationParser lee las referencias antes que los enlaces. Al ser un parser
// inline no mira dentro del código.
type citationParser struct{}

func (citationParser) Trigger() []byte { return []byte{'['} }

func (citationParser) Parse(_ ast.Node, block text.Reader, _ parser.Context) ast.Node {
	line, _ := block.PeekLine()
	m := citationRef.FindSubmatch(line)
	if m == nil {
		return nil
	}
	c := &citation{}
	for _, field := range strings.Split(string(m[1]), ",") {
		n, err := strconv.Atoi(strings.TrimSpace(field))
		if err != nil {
			n = 0 // demasiado grande: no es de ningún Fragmento
		}
		c.numbers = append(c.numbers, n)
	}
	block.Advance(len(m[0]))
	return c
}

// citationRenderer pinta cada referencia válida como un enlace a su Fragmento;
// las demás desaparecen.
type citationRenderer struct {
	hrefs []string
	cited int
}

func (r *citationRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindCitation, r.render)
}

func (r *citationRenderer) render(w util.BufWriter, _ []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	for _, i := range n.(*citation).numbers {
		if i < 1 || i > len(r.hrefs) {
			continue
		}
		r.cited++
		if r.hrefs[i-1] == "" {
			fmt.Fprintf(w, `<span class="citation">[%d]</span>`, i)
			continue
		}
		fmt.Fprintf(w, `<a class="citation" href="%s">[%d]</a>`, util.EscapeHTML([]byte(r.hrefs[i-1])), i)
	}
	return ast.WalkContinue, nil
}

// Answer convierte en HTML seguro el texto que escribió un modelo: sin HTML
// crudo, imágenes ni enlaces, salvo las Citas. hrefs son las direcciones de los
// Fragmentos que se le enviaron («[1]» es hrefs[0]), vacía la del que ya no se
// puede enlazar, cuya Cita queda sin enlace; cited, cuántas Citas válidas quedan.
func Answer(content string, hrefs []string) (html string, cited int, err error) {
	cr := &citationRenderer{hrefs: hrefs}
	md := goldmark.New(
		goldmark.WithExtensions(extension.Table, extension.Strikethrough),
		goldmark.WithParserOptions(parser.WithInlineParsers(util.Prioritized(citationParser{}, 150))),
		goldmark.WithRendererOptions(renderer.WithNodeRenderers(util.Prioritized(cr, 100))),
	)
	src := []byte(content)
	doc := md.Parser().Parse(text.NewReader(src))
	sanitize(doc, src)
	var buf bytes.Buffer
	if err := md.Renderer().Render(&buf, src, doc); err != nil {
		return "", 0, err
	}
	return buf.String(), cr.cited, nil
}

// sanitize quita del árbol lo que una Respuesta no puede llevar.
func sanitize(doc ast.Node, src []byte) {
	var drop, unwrap []ast.Node
	var code []*ast.FencedCodeBlock
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.RawHTML, *ast.HTMLBlock, *ast.Image, *ast.AutoLink:
			drop = append(drop, n)
			return ast.WalkSkipChildren, nil
		case *ast.Link:
			unwrap = append(unwrap, n)
		case *ast.FencedCodeBlock:
			code = append(code, n)
		}
		return ast.WalkContinue, nil
	})
	for _, n := range unwrap {
		parent := n.Parent()
		for n.HasChildren() {
			parent.InsertBefore(parent, n, n.FirstChild())
		}
		parent.RemoveChild(parent, n)
	}
	for _, n := range drop {
		n.Parent().RemoveChild(n.Parent(), n)
	}
	// Un bloque mermaid se dibujaría en el navegador, con sus enlaces.
	for _, c := range code {
		if c.Info == nil {
			continue
		}
		info := c.Info.Segment.Value(src)
		if !plainLanguage.Match(info) || bytes.HasPrefix(bytes.ToLower(info), []byte("mermaid")) {
			c.Info = nil
		}
	}
}
