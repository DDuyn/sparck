package web

// selectField son los datos de un desplegable (plantilla select).
type selectField struct {
	Label, Name string
	Any         string // texto de la opción vacía: «Todas», «Todos»
	Options     []string
	Selected    string
}

// newSelect construye un desplegable desde la plantilla.
func newSelect(label, name, anyLabel string, options []string, selected string) selectField {
	return selectField{Label: label, Name: name, Any: anyLabel, Options: options, Selected: selected}
}
