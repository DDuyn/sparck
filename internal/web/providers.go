package web

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/dduyn/sparck/internal/library"
)

// providerTag es una etiqueta de la tarjeta de un Proveedor. Class la colorea:
// "rec", "good" o vacío.
type providerTag struct {
	Class string `json:"class"`
	Label string `json:"label"`
}

// extLink es un enlace externo: la documentación de un Proveedor o un ejemplo
// de dirección (Label es el servidor y URL su dirección).
type extLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// providerInfo es la presentación de un Proveedor: lo único del catálogo de la
// web que no sale del catálogo de `internal/embedding`. Se lee de
// providers.json, donde la clave es el id del Proveedor; añadir uno es añadir
// su entrada allí. Sin entrada se muestra con su id y el icono genérico.
type providerInfo struct {
	Name        string        `json:"name"`
	Description string        `json:"description"`
	Tags        []providerTag `json:"tags"`
	// Icon es el id del símbolo del sprite: «b-…» para un logo de marca,
	// «i-…» para un icono genérico de línea.
	Icon        string    `json:"icon"`
	Recommended bool      `json:"recommended"` // va en «Recomendado»; solo Ollama
	Prepare     string    `json:"prepare"`
	Links       []extLink `json:"links"`
	// Command es lo que hay que copiar para dejar el Proveedor listo; {model}
	// se sustituye por el modelo recomendado.
	Command  string    `json:"command"`
	Examples []extLink `json:"examples"`
	// Models lleva a donde se consiguen modelos de embeddings; se muestra si el
	// Proveedor responde sin ninguno y no tiene comando.
	Models extLink `json:"models"`
}

//go:embed providers.json
var presentationJSON []byte

// providerPresentation es la tabla de presentación, una entrada por Proveedor
// del catálogo. Un providers.json mal formado detiene el arranque.
var providerPresentation = mustParsePresentation(presentationJSON)

func mustParsePresentation(data []byte) map[string]providerInfo {
	m, err := parsePresentation(data)
	if err != nil {
		panic(err)
	}
	return m
}

// parsePresentation lee la presentación de los Proveedores en JSON: rechaza
// campos desconocidos y entradas sin nombre.
func parsePresentation(data []byte) (map[string]providerInfo, error) {
	var out map[string]providerInfo
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		return nil, fmt.Errorf("provider presentation: %w", err)
	}
	for id, info := range out {
		if info.Name == "" {
			return nil, fmt.Errorf("provider presentation: %q has no name", id)
		}
	}
	return out, nil
}

// presentationOf devuelve la presentación del Proveedor; sin fila, su id con el
// icono genérico.
func presentationOf(p library.Provider) providerInfo {
	info, ok := providerPresentation[p.ID]
	if !ok {
		return providerInfo{Name: p.ID, Icon: "i-plug"}
	}
	if info.Icon == "" {
		info.Icon = "i-plug"
	}
	return info
}

// cardView es la tarjeta de un Proveedor en el catálogo y en el resumen de /settings.
type cardView struct {
	ID        string
	Adapter   string
	Info      providerInfo
	Current   bool   // es el Proveedor de la configuración vigente
	Connected bool   // vigente, activo y sin causa de fallo
	Problem   string // vigente con fallo: la causa con la ayuda del catálogo
	Base      string // ruta del catálogo al que enlaza la tarjeta
}

// catalogView son los datos del catálogo.
type catalogView struct {
	Recommended, Others []cardView
	Error               *fieldErr // un Proveedor desconocido al guardar
	Welcome             bool      // es el paso 2 de la bienvenida
}

// Base es la ruta del catálogo de Proveedores del contexto.
func (v *catalogView) Base() string { return embeddingsBase(v.Welcome) }

// cards devuelve las tarjetas del catálogo con la marca del Proveedor vigente:
// «Conectado» si su estado no tiene causa de fallo, «Con problemas» si la tiene.
// Sin Proveedor activo (Solo texto) no hay conexión que marcar.
func (s *server) cards(r *http.Request) []cardView {
	cfg := s.lib.Config().Embeddings
	cur := library.ProviderOf(cfg)
	st, err := s.lib.Status(r.Context())
	if err != nil {
		log.Printf("web: status: %v", err)
	}
	var out []cardView
	for _, p := range library.Providers() {
		c := cardView{ID: p.ID, Adapter: p.Adapter, Info: presentationOf(p)}
		if p.ID == cur.ID {
			c.Current = true
			if err == nil && st.Embeddings.Enabled {
				if cause := st.Embeddings.Cause; cause != "" {
					c.Problem = failureText(cause, p, cfg.Model)
				} else {
					c.Connected = true
				}
			}
		}
		out = append(out, c)
	}
	return out
}

func (s *server) catalogView(r *http.Request, welcome bool) *catalogView {
	v := &catalogView{Welcome: welcome}
	var textOnly []cardView // «Solo texto» cierra la lista
	for _, c := range s.cards(r) {
		c.Base = v.Base()
		switch {
		case c.Info.Recommended:
			v.Recommended = append(v.Recommended, c)
		case c.Adapter == "none":
			textOnly = append(textOnly, c)
		default:
			v.Others = append(v.Others, c)
		}
	}
	v.Others = append(v.Others, textOnly...)
	return v
}

// currentCard es la tarjeta del Proveedor vigente, para el resumen de /settings.
func (s *server) currentCard(r *http.Request) *cardView {
	for _, c := range s.cards(r) {
		if c.Current {
			return &c
		}
	}
	return nil
}

func (s *server) renderProviders(w http.ResponseWriter, r *http.Request, status int, v *catalogView) {
	data := &pageData{Catalog: v}
	s.withTree(r, data, "", "")
	s.render(w, r, status, "providers", data)
}

func (s *server) renderProvider(w http.ResponseWriter, r *http.Request, status int, v *embeddingsView) {
	s.markCheck(v)
	data := &pageData{Detail: v}
	s.withTree(r, data, "", "")
	s.render(w, r, status, "provider", data)
}

func (s *server) embeddingsCatalog(w http.ResponseWriter, r *http.Request) {
	s.renderProviders(w, r, http.StatusOK, s.catalogView(r, false))
}

// welcomeCatalog es el paso 2 de la bienvenida: el mismo catálogo, sin
// redirigir aunque ya haya Fuentes.
func (s *server) welcomeCatalog(w http.ResponseWriter, r *http.Request) {
	v := s.catalogView(r, true)
	s.renderProviders(w, r, http.StatusOK, v)
}

func (s *server) welcomeDetail(w http.ResponseWriter, r *http.Request) {
	s.providerDetail(w, r, true)
}

// embeddingsDetail es el detalle guiado de un Proveedor del catálogo.
func (s *server) embeddingsDetail(w http.ResponseWriter, r *http.Request) {
	s.providerDetail(w, r, false)
}

func (s *server) providerDetail(w http.ResponseWriter, r *http.Request, welcome bool) {
	p, ok := library.Lookup(r.PathValue("provider"))
	if !ok {
		s.notFound(w, r)
		return
	}
	cfg := s.lib.Config().Embeddings
	v := s.newEmbeddingsView(p)
	if library.ProviderOf(cfg).ID == p.ID {
		v = s.viewFromConfig(cfg)
		v.Configured = p.Adapter != "none"
	}
	v.Welcome = welcome
	s.renderProvider(w, r, http.StatusOK, v)
}

// Los métodos siguientes son las reglas de los pasos del detalle; la plantilla
// solo los dispone.

// Command devuelve el comando de «Prepáralo» con el modelo recomendado puesto.
func (v *embeddingsView) Command() string {
	return strings.ReplaceAll(v.Info.Command, "{model}", v.Provider.DefaultModel)
}

// PrepareOpen: «Prepáralo» va abierto salvo que el Proveedor ya esté
// configurado, porque entonces ya se hizo.
func (v *embeddingsView) PrepareOpen() bool { return !v.Configured }

// HasConnection dice si existe el paso «Conexión»: solo si el Proveedor pide
// dirección o clave.
func (v *embeddingsView) HasConnection() bool { return v.Provider.AsksEndpoint || v.Provider.AsksKey }

// HasModel dice si el Proveedor tiene un modelo que elegir.
func (v *embeddingsView) HasModel() bool { return v.Provider.Adapter != "none" }

// EndpointOpen: la dirección va abierta si es obligatoria, si trae un valor
// distinto del de por defecto o si tiene un error.
func (v *embeddingsView) EndpointOpen() bool {
	return v.Provider.EndpointRequired || v.Endpoint != v.Provider.DefaultEndpoint || v.Errors["endpoint"] != nil
}

// EnvOpen: la variable de entorno va plegada salvo que traiga un valor o un
// error de la clave.
func (v *embeddingsView) EnvOpen() bool { return v.KeyEnv != "" || v.Errors["key"] != nil }

// ModelChoices son el modelo recomendado y las sugerencias del catálogo, sin repetir.
func (v *embeddingsView) ModelChoices() []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range append([]string{v.Provider.DefaultModel}, v.Suggestions...) {
		if m != "" && !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	return out
}

// OtherModels son las sugerencias del catálogo menos el modelo recomendado.
func (v *embeddingsView) OtherModels() []string {
	var out []string
	for _, m := range v.ModelChoices() {
		if m != v.Provider.DefaultModel {
			out = append(out, m)
		}
	}
	return out
}

// markCheck decide si la comprobación se pide sola al abrir el detalle: solo si
// el Proveedor sabe listar y ya tiene dirección y, si exige clave, una clave
// guardada o una variable de entorno con valor.
func (s *server) markCheck(v *embeddingsView) {
	p := v.Provider
	if !p.CanList || v.Endpoint == "" && p.AsksEndpoint {
		return
	}
	if p.KeyRequired {
		k := s.lib.EmbeddingsKey(library.EmbeddingsConfig{APIKeyRef: p.Credential, APIKeyEnv: v.KeyEnv}, "")
		if k.Source == library.KeyNone {
			return
		}
	}
	v.CheckReady = true
}

// OtherValue es el valor de «Otro…» en la plantilla.
func (v *embeddingsView) OtherValue() string { return otherModel }

// EmbedModels son los modelos listados cuyo nombre contiene «embed» (sin
// distinguir mayúsculas), en el orden de la lista.
func (v *embeddingsView) EmbedModels() []string { return v.partition(true) }

// RestModels son los demás modelos listados, para «Otros modelos».
func (v *embeddingsView) RestModels() []string { return v.partition(false) }

func (v *embeddingsView) partition(embed bool) []string {
	var out []string
	for _, m := range v.Models {
		if strings.Contains(strings.ToLower(m), "embed") == embed {
			out = append(out, m)
		}
	}
	return out
}

// Chosen es el modelo de la lista que va marcado; vacío si va «Otro…». Gana el
// modelo ya elegido si está en la lista; si no, y sin tocar el recomendado, el
// recomendado o el primero de embeddings.
func (v *embeddingsView) Chosen() string {
	for _, m := range v.Models {
		if m == v.Model {
			return m
		}
	}
	if v.Model != "" && v.Model != v.Provider.DefaultModel {
		return ""
	}
	embed := v.EmbedModels()
	for _, m := range embed {
		if m == v.Provider.DefaultModel {
			return m
		}
	}
	if len(embed) > 0 {
		return embed[0]
	}
	return ""
}

// OtherText es el nombre escrito a mano que acompaña a «Otro…».
func (v *embeddingsView) OtherText() string {
	if v.Chosen() == "" && v.Model != v.Provider.DefaultModel {
		return v.Model
	}
	return ""
}

// RestOpen: «Otros modelos» va abierto si el modelo marcado está dentro.
func (v *embeddingsView) RestOpen() bool {
	c := v.Chosen()
	for _, m := range v.RestModels() {
		if m == c && c != "" {
			return true
		}
	}
	return false
}

// NoEmbedModels: el Proveedor responde pero no tiene ningún modelo de embeddings.
func (v *embeddingsView) NoEmbedModels() bool { return v.Listed && len(v.EmbedModels()) == 0 }
