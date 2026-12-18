package mdparse

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// heading es un encabezado Markdown encontrado fuera de bloques de código.
type heading struct {
	level  int    // 1–6
	text   string // texto plano, sin marcas inline
	anchor string // id único dentro del documento
	start  int    // índice de su primera línea
	end    int    // índice de la línea siguiente a la última del encabezado
}

var (
	atxHeading = regexp.MustCompile(`^ {0,3}(#{1,6})[ \t]+(.*?)(?:[ \t]+#+)?[ \t]*$`)
	// setextUnderline es la línea de === (H1) o --- (H2) bajo el texto del encabezado.
	setextUnderline = regexp.MustCompile(`^ {0,3}(=+|-+)[ \t]*$`)
	orderedListItem = regexp.MustCompile(`^\d+[.)](\s|$)`)
	inlineLink      = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
)

// splitLines separa en líneas y quita el "\r" de los finales CRLF.
func splitLines(s string) []string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSuffix(l, "\r")
	}
	return lines
}

// fenceMarker reconoce una línea de valla de código (``` o ~~~, con hasta tres
// espacios de sangría) y devuelve su carácter, su longitud y el resto de la
// línea (la "info string").
func fenceMarker(line string) (ch byte, n int, rest string, ok bool) {
	s := strings.TrimLeft(line, " ")
	if len(line)-len(s) > 3 || s == "" || (s[0] != '`' && s[0] != '~') {
		return 0, 0, "", false
	}
	ch = s[0]
	for n < len(s) && s[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0, "", false
	}
	return ch, n, s[n:], true
}

// fencedLines marca las líneas que pertenecen a un bloque de código con vallas,
// incluidas las propias vallas. Una valla se cierra solo con el mismo carácter
// y al menos tantos como la abrieron; una sin cerrar llega al final.
func fencedLines(lines []string) []bool {
	fenced := make([]bool, len(lines))
	var openCh byte
	openN := 0
	for i, line := range lines {
		ch, n, rest, ok := fenceMarker(line)
		if openCh != 0 {
			fenced[i] = true
			if ok && ch == openCh && n >= openN && strings.TrimSpace(rest) == "" {
				openCh = 0
			}
			continue
		}
		// Una valla de ` no puede llevar ` en su info string (sería código inline).
		if ok && !(ch == '`' && strings.Contains(rest, "`")) {
			openCh, openN = ch, n
			fenced[i] = true
		}
	}
	return fenced
}

// scanHeadings devuelve todos los encabezados (H1–H6) en orden de aparición,
// ya con su ancla. Las anclas se numeran sobre todos los niveles para coincidir
// con las que genera el renderizador. Reconoce los encabezados con # y los
// subrayados (setext) de una sola línea; los subrayados de varias líneas no.
func scanHeadings(lines []string, fenced []bool) []heading {
	var hs []heading
	anchors := NewAnchors()
	for i, line := range lines {
		if fenced[i] {
			continue
		}
		level, raw, end := 0, "", i+1
		if m := atxHeading.FindStringSubmatch(line); m != nil {
			level, raw = len(m[1]), m[2]
		} else if isSetextText(lines, fenced, i) {
			level, raw, end = 1, line, i+2
			if strings.TrimSpace(lines[i+1])[0] == '-' {
				level = 2
			}
		}
		text := PlainText(raw)
		if level == 0 || text == "" {
			continue
		}
		hs = append(hs, heading{level: level, text: text, anchor: anchors.Next(raw), start: i, end: end})
	}
	return hs
}

// isSetextText indica si lines[i] es el texto de un encabezado subrayado: una
// línea que abre párrafo (la anterior está en blanco o no hay), seguida de una
// línea de === o ---. Se descartan las líneas que empiezan como otro bloque
// (lista, cita, tabla, HTML) o que ya son un subrayado.
func isSetextText(lines []string, fenced []bool, i int) bool {
	if i+1 >= len(lines) || fenced[i+1] || !setextUnderline.MatchString(lines[i+1]) {
		return false
	}
	if i > 0 && strings.TrimSpace(lines[i-1]) != "" {
		return false
	}
	s := strings.TrimLeft(lines[i], " ")
	if s == "" || len(lines[i])-len(s) > 3 || strings.Trim(s, "=- \t") == "" {
		return false
	}
	return !strings.ContainsRune("#>-+*|<", rune(s[0])) && !orderedListItem.MatchString(s)
}

// PlainText quita las marcas inline más comunes de un texto de encabezado:
// enlaces (se queda el texto), código y énfasis.
func PlainText(s string) string {
	s = inlineLink.ReplaceAllString(s, "$1")
	s = strings.NewReplacer("`", "", "*", "").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

// Anchors genera ids de encabezado únicos dentro de un documento: sobre el
// texto plano del encabezado, minúsculas, espacios a guiones y sin puntuación
// (conserva letras Unicode, dígitos, "-" y "_"). Un id repetido recibe el
// sufijo -1, -2…; un encabezado sin caracteres válidos se llama "heading". Es
// el esquema de GitHub. El renderizador usa este mismo generador para que los
// ids del HTML coincidan con las anclas de los Fragmentos.
type Anchors struct {
	used map[string]bool
}

// NewAnchors crea un generador para un documento.
func NewAnchors() *Anchors { return &Anchors{used: map[string]bool{}} }

// Next devuelve el id del siguiente encabezado, a partir de su texto tal como
// está escrito en el Markdown (con sus marcas inline).
func (a *Anchors) Next(raw string) string {
	base := slug(PlainText(raw))
	id := base
	for i := 1; a.used[id]; i++ {
		id = base + "-" + strconv.Itoa(i)
	}
	a.used[id] = true
	return id
}

// Reserve marca un id como usado (p. ej. uno puesto a mano en el documento).
func (a *Anchors) Reserve(id string) { a.used[id] = true }
func slug(text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(text)) {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r), unicode.IsMark(r), r == '_', r == '-':
			b.WriteRune(r)
		case unicode.IsSpace(r):
			b.WriteByte('-')
		}
	}
	if b.Len() == 0 {
		return "heading"
	}
	return b.String()
}
