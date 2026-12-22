package web

import "fmt"

// cardHead son los datos de la cabecera de una tarjeta (plantilla card-open).
type cardHead struct {
	Title, ID, Class, Icon, Role string
	Open                         bool
}

// newCard construye la cabecera de una tarjeta desde la plantilla: el título,
// si va abierta y, por pares, los atributos opcionales (id, class, icon, role).
func newCard(title string, open bool, attrs ...string) (cardHead, error) {
	c := cardHead{Title: title, Open: open}
	if len(attrs)%2 != 0 {
		return c, fmt.Errorf("card %q: attributes go in pairs", title)
	}
	for i := 0; i < len(attrs); i += 2 {
		switch v := attrs[i+1]; attrs[i] {
		case "id":
			c.ID = v
		case "class":
			c.Class = v
		case "icon":
			c.Icon = v
		case "role":
			c.Role = v
		default:
			return c, fmt.Errorf("card %q: unknown attribute %q", title, attrs[i])
		}
	}
	return c, nil
}
