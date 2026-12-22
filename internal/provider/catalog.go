// Package provider reúne lo común de los Proveedores, sirvan para calcular
// vectores o para generar texto: catálogo, validación, causas de fallo, listado
// de modelos y transporte HTTP. No sabe para qué se usa cada Proveedor.
package provider

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

// Purpose es para qué se usa un Proveedor. El modelo recomendado y el nombre de
// la Credencial dependen de ello.
type Purpose string

const (
	Embeddings Purpose = "embeddings" // calcular vectores
	Librarian  Purpose = "librarian"  // responder preguntas
)

// Use son los datos de un Proveedor propios de un Purpose.
type Use struct {
	Credential   string   `json:"credential"`
	DefaultModel string   `json:"default_model"`
	Suggestions  []string `json:"suggestions"`
}

// Provider es una entrada del catálogo: las reglas de un Proveedor que el
// formulario de Ajustes, Open, Reconfigure y Apply comparten. Se leen de
// providers.json.
type Provider struct {
	ID              string `json:"id"`               // "none", "openai", "ollama", "other"…: el valor del campo provider del formulario
	Adapter         string `json:"adapter"`          // protocolo con el que se habla con él ("none", "ollama", "openai" o "copilot")
	DefaultEndpoint string `json:"default_endpoint"` // endpoint por defecto; vacío si no tiene
	// Fallback hace que el Proveedor recoja los endpoints de su Adaptador que
	// ningún otro Proveedor reclama (Ollama en otra máquina, un servidor
	// compatible con OpenAI cualquiera).
	Fallback         bool `json:"fallback"`
	AsksEndpoint     bool `json:"asks_endpoint"`     // el formulario pide el endpoint
	EndpointRequired bool `json:"endpoint_required"` // sin endpoint no se puede abrir
	AsksKey          bool `json:"asks_key"`          // el formulario pide la clave
	KeyRequired      bool `json:"key_required"`      // sin clave no se puede abrir
	CanList          bool `json:"can_list"`          // sabe listar sus modelos
	// Program dice que se habla con él a través de un programa que la persona
	// instala y Sparck arranca, no por HTTP.
	Program bool `json:"program"`
	// Only es el único uso para el que se ofrece; vacío, para todos.
	Only         Purpose  `json:"only"`
	Credential   string   `json:"credential"`
	DefaultModel string   `json:"default_model"`
	Suggestions  []string `json:"suggestions"`
	// Librarian son los datos para el Bibliotecario; Credential, DefaultModel y
	// Suggestions de arriba son los de los embeddings.
	Librarian Use `json:"librarian"`
	// Help es la ayuda accionable de cada causa de fallo, en castellano. {model}
	// se sustituye por el modelo configurado.
	Help map[Cause]string `json:"help"`
}

// For devuelve el Proveedor con el modelo, las sugerencias y la Credencial de
// purpose. Los del Bibliotecario nunca heredan los de los embeddings.
func (p Provider) For(purpose Purpose) Provider {
	if purpose == Librarian {
		p.Credential, p.DefaultModel, p.Suggestions = p.Librarian.Credential, p.Librarian.DefaultModel, p.Librarian.Suggestions
	}
	return p
}

// Serves dice si el Proveedor se ofrece para purpose.
func (p Provider) Serves(purpose Purpose) bool { return p.Only == "" || p.Only == purpose }

// HelpFor devuelve la ayuda de este Proveedor para cause, con model puesto; vacía
// si el catálogo no tiene ayuda para esa causa.
func (p Provider) HelpFor(cause Cause, model string) string {
	return strings.ReplaceAll(p.Help[cause], "{model}", model)
}

// SameModel dice si a y b nombran el mismo modelo en este Proveedor. En Ollama un
// nombre sin etiqueta equivale a «:latest», que es como los lista.
func (p Provider) SameModel(a, b string) bool {
	if p.Adapter == "ollama" {
		a, b = strings.TrimSuffix(a, ":latest"), strings.TrimSuffix(b, ":latest")
	}
	return a == b
}

//go:embed providers.json
var catalogJSON []byte

// Catalog es la única fuente de las reglas de los Proveedores, leída de
// providers.json. Añadir uno es añadir su entrada allí (más un Adaptador, si
// hace falta uno nuevo, y su presentación en la web). Un providers.json mal
// formado detiene el arranque: está embebido, así que es un error de build.
var Catalog = mustParseCatalog(catalogJSON)

func mustParseCatalog(data []byte) []Provider {
	c, err := ParseCatalog(data)
	if err != nil {
		panic(err)
	}
	return c
}

// ParseCatalog lee un catálogo de Proveedores en JSON. Rechaza campos
// desconocidos, ids vacíos o repetidos, Adaptadores vacíos y causas de fallo
// o usos que no existen.
func ParseCatalog(data []byte) ([]Provider, error) {
	var out []Provider
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		return nil, fmt.Errorf("provider catalog: %w", err)
	}
	seen := map[string]bool{}
	for i, p := range out {
		switch {
		case p.ID == "":
			return nil, fmt.Errorf("provider catalog: entry %d has no id", i)
		case p.Adapter == "":
			return nil, fmt.Errorf("provider catalog: provider %q has no adapter", p.ID)
		case seen[p.ID]:
			return nil, fmt.Errorf("provider catalog: duplicate id %q", p.ID)
		case p.Only != "" && p.Only != Embeddings && p.Only != Librarian:
			return nil, fmt.Errorf("provider catalog: provider %q is only for unknown purpose %q", p.ID, p.Only)
		}
		seen[p.ID] = true
		for c := range p.Help {
			switch c {
			case CauseUnreachable, CauseUnauthorized, CauseModelNotFound, CauseOther:
			default:
				return nil, fmt.Errorf("provider catalog: provider %q has help for unknown cause %q", p.ID, c)
			}
		}
	}
	return out, nil
}

// Lookup devuelve el Proveedor del catálogo con ese id.
func Lookup(id string) (Provider, bool) {
	for _, p := range Catalog {
		if p.ID == id {
			return p, true
		}
	}
	return Provider{}, false
}

// ProviderOf deduce el Proveedor de una configuración a partir de su Adaptador
// y su endpoint: el único sitio donde se hace. Un Adaptador desconocido no
// tiene Proveedor (ok = false).
func ProviderOf(adapter, endpoint string) (Provider, bool) {
	if adapter == "" {
		adapter = "none"
	}
	var fallback *Provider
	var named *Provider
	host := hostOf(endpoint)
	for i := range Catalog {
		p := &Catalog[i]
		if p.Adapter != adapter {
			continue
		}
		switch {
		case p.Fallback:
			if fallback == nil {
				fallback = p
			}
		case named == nil && (endpoint == "" || (host != "" && host == hostOf(p.DefaultEndpoint))):
			named = p
		}
	}
	switch {
	case named != nil:
		return *named, true
	case fallback != nil:
		return *fallback, true
	}
	return Provider{}, false
}

func hostOf(endpoint string) string {
	u, err := url.Parse(endpoint)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// ConfigEndpoint es el endpoint que se guarda en el YAML cuando la persona
// eligió p y escribió entered (solo si p pide el endpoint). Si coincide con el
// de por defecto del Adaptador se deja vacío, como siempre.
func (p Provider) ConfigEndpoint(entered string) string {
	if p.AsksEndpoint {
		return entered
	}
	switch {
	case p.DefaultEndpoint == "", p.Adapter == "openai" && p.DefaultEndpoint == OpenAIEndpoint,
		p.Adapter == "ollama" && p.DefaultEndpoint == OllamaEndpoint:
		return ""
	}
	return p.DefaultEndpoint
}
