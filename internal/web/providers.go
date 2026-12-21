package web

import (
	"log"
	"net/http"
	"strings"

	"github.com/dduyn/sparck/internal/library"
)

// providerTag es una etiqueta de la tarjeta de un Proveedor. Class la colorea:
// "rec", "good" o vacío.
type providerTag struct{ Class, Label string }

// extLink es un enlace externo: la documentación de un Proveedor o un ejemplo
// de dirección (Label es el servidor y URL su dirección).
type extLink struct{ Label, URL string }

// providerInfo es la presentación de un Proveedor: lo único del catálogo de la
// web que no sale del catálogo de `internal/embedding`. Añadir un Proveedor es
// añadir su fila aquí; sin fila se muestra con su id y el icono genérico.
type providerInfo struct {
	Name        string
	Description string
	Tags        []providerTag
	// Icon es el id del símbolo del sprite: «b-…» para un logo de marca,
	// «i-…» para un icono genérico de línea.
	Icon        string
	Recommended bool // va en «Recomendado»; solo Ollama
	Prepare     string
	Links       []extLink
	// Command es lo que hay que copiar para dejar el Proveedor listo; {model}
	// se sustituye por el modelo recomendado.
	Command  string
	Examples []extLink
}

// providerPresentation es la tabla de presentación, una fila por Proveedor del
// catálogo.
var providerPresentation = map[string]providerInfo{
	"ollama": {
		Name:        "Ollama",
		Description: "En tu ordenador. Gratis y privado: tus documentos no salen de tu equipo.",
		Tags:        []providerTag{{"rec", "Recomendado"}, {"good", "Gratis"}, {"", "Privado"}},
		Icon:        "b-ollama",
		Recommended: true,
		Prepare:     "Ollama es un programa gratuito que ejecuta modelos de IA en tu ordenador; Sparck lo usa para entender el significado de tus documentos. Instálalo, ábrelo y descarga un modelo de embeddings: un modelo que convierte texto en números que se pueden comparar.",
		Links: []extLink{
			{"Descargar Ollama", "https://ollama.com/download"},
			{"Modelos de embeddings", "https://ollama.com/search?c=embedding"},
			{"Documentación de Ollama", "https://docs.ollama.com"},
		},
		Command: "ollama pull {model}",
	},
	"openai": {
		Name:        "OpenAI",
		Description: "En la nube de OpenAI. Muy buena calidad; se paga por uso y necesita una clave.",
		Tags:        []providerTag{{"", "Necesita clave"}, {"", "De pago"}},
		Icon:        "b-openai",
		Prepare:     "Entra en tu cuenta de OpenAI y crea una clave de API. Se paga por uso: indexar unos miles de documentos suele costar céntimos.",
		Links: []extLink{
			{"Crear una clave", "https://platform.openai.com/api-keys"},
			{"Guía de embeddings", "https://platform.openai.com/docs/guides/embeddings"},
			{"Precios", "https://openai.com/api/pricing"},
		},
	},
	"other": {
		Name:        "Otro compatible con OpenAI",
		Description: "Tu propio servidor: LM Studio, LocalAI, vLLM…",
		Tags:        []providerTag{{"", "Avanzado"}},
		Icon:        "i-server",
		Prepare:     "Sirve cualquier servidor que hable el protocolo de embeddings de OpenAI. Arráncalo y busca «OpenAI compatible» o «API server» en su documentación para saber su dirección.",
		Links: []extLink{
			{"LM Studio", "https://lmstudio.ai/docs"},
			{"LocalAI", "https://localai.io"},
		},
		Examples: []extLink{
			{"LM Studio", "http://localhost:1234/v1"},
			{"LocalAI", "http://localhost:8080/v1"},
			{"vLLM", "http://localhost:8000/v1"},
		},
	},
	"none": {
		Name:        "Solo texto",
		Description: "Sin búsqueda por significado. Sparck busca por palabras; puedes activarla luego.",
		Icon:        "i-text",
		Prepare:     "Sparck encontrará los documentos que contengan las palabras que escribas. Puedes activar la búsqueda por significado cuando quieras desde Ajustes.",
	},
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
}

// catalogView son los datos del catálogo.
type catalogView struct {
	Recommended, Others []cardView
	Error               *fieldErr // un Proveedor desconocido al guardar
}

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

func (s *server) catalogView(r *http.Request) *catalogView {
	v := &catalogView{}
	var textOnly []cardView // «Solo texto» cierra la lista
	for _, c := range s.cards(r) {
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
	data := &pageData{Detail: v}
	s.withTree(r, data, "", "")
	s.render(w, r, status, "provider", data)
}

func (s *server) embeddingsCatalog(w http.ResponseWriter, r *http.Request) {
	s.renderProviders(w, r, http.StatusOK, s.catalogView(r))
}

// embeddingsDetail es el detalle guiado de un Proveedor del catálogo.
func (s *server) embeddingsDetail(w http.ResponseWriter, r *http.Request) {
	p, ok := library.Lookup(r.PathValue("provider"))
	if !ok {
		s.notFound(w, r)
		return
	}
	cfg := s.lib.Config().Embeddings
	v := s.newEmbeddingsView(p)
	if library.ProviderOf(cfg).ID == p.ID {
		v = s.viewFromConfig(cfg)
	}
	s.renderProvider(w, r, http.StatusOK, v)
}

// Los métodos siguientes son las reglas de los pasos del detalle; la plantilla
// solo los dispone.

// Command devuelve el comando de «Prepáralo» con el modelo recomendado puesto.
func (v *embeddingsView) Command() string {
	return strings.ReplaceAll(v.Info.Command, "{model}", v.Provider.DefaultModel)
}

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
