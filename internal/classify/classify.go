// Package classify asigna un Tipo a cada Documento según reglas glob sobre su
// ruta relativa y extrae el id de spec de rutas specs/<id>-<slug>/. Es puro:
// no toca disco ni base de datos.
package classify

import (
	"fmt"
	"regexp"

	"github.com/bmatcuk/doublestar/v4"
)

// TypeDoc es el Tipo de los Documentos que ninguna regla clasifica.
const TypeDoc = "doc"

// Rule asigna Type a las rutas que casan con Pattern (glob, "/" como separador).
type Rule struct {
	Pattern string
	Type    string
}

// Classification es el resultado de clasificar una ruta.
type Classification struct {
	Type     string
	SpecID   string
	SpecSlug string
}

// DefaultRules son las reglas orientadas a speckit; se usan cuando la
// configuración no define las suyas.
func DefaultRules() []Rule {
	return []Rule{
		{"**/constitution*.md", "constitution"},
		{"**/specs/*/spec.md", "spec"},
		{"**/specs/*/plan.md", "plan"},
		{"**/specs/*/tasks.md", "tasks"},
		{"**/specs/**", "spec-artifact"},
		{"**/skills/**", "skill"},
		{"**/*", TypeDoc},
	}
}

// Classifier aplica una lista ordenada de reglas: gana la primera que encaja.
type Classifier struct {
	rules []Rule
}

// New crea un Classifier. Sin reglas usa DefaultRules. Falla si alguna regla
// no tiene patrón o tipo, o si su patrón no es un glob válido.
func New(rules []Rule) (Classifier, error) {
	if len(rules) == 0 {
		rules = DefaultRules()
	}
	for i, r := range rules {
		if r.Pattern == "" || r.Type == "" {
			return Classifier{}, fmt.Errorf("classify: rule #%d: pattern and type are required", i+1)
		}
		if !doublestar.ValidatePattern(r.Pattern) {
			return Classifier{}, fmt.Errorf("classify: rule #%d: invalid pattern %q", i+1, r.Pattern)
		}
	}
	return Classifier{rules: append([]Rule(nil), rules...)}, nil
}

var specDir = regexp.MustCompile(`(?:^|/)specs/(\d+)-([^/]+)/`)

// Types devuelve los Tipos que pueden salir de las reglas, en orden de primera
// aparición, más "doc" (el Tipo de lo que ninguna regla clasifica).
func (c Classifier) Types() []string {
	var out []string
	seen := map[string]bool{}
	for _, r := range append(append([]Rule(nil), c.rules...), Rule{Type: TypeDoc}) {
		if !seen[r.Type] {
			seen[r.Type] = true
			out = append(out, r.Type)
		}
	}
	return out
}

// Classify clasifica una ruta relativa. Sin regla que case, el Tipo es "doc".
func (c Classifier) Classify(relPath string) Classification {
	out := Classification{Type: TypeDoc}
	for _, r := range c.rules {
		if ok, _ := doublestar.Match(r.Pattern, relPath); ok {
			out.Type = r.Type
			break
		}
	}
	if m := specDir.FindStringSubmatch(relPath); m != nil {
		out.SpecID, out.SpecSlug = m[1], m[2]
	}
	return out
}
