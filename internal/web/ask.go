package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/dduyn/sparck/internal/library"
)

// askView son los datos de /ask.
type askView struct {
	Provider string // nombre del Proveedor; vacío: no hay ninguno
	Model    string
	Sources  []string
	Source   string // Fuente a la que se limita la pregunta
	Question string // la que queda por preguntar
	Number   int64  // conversación guardada en la que se pregunta; 0 si no hay
	SavedIn  int64  // en la que se acaba de guardar la Respuesta; 0 si no se ha guardado
	TextOnly bool   // sin búsqueda por significado
	Turns    []turnView
	IDPrefix string       // de los ids del formulario: el panel y la página pueden coincidir
	History  *historyView // las conversaciones anteriores; nil: no se enseñan
}

// historyView es la lista de conversaciones guardadas.
type historyView struct {
	Unreadable bool // no se pueden leer: se avisa en lugar de la lista
	Items      []conversationView
	More       bool // hay más de las que se enseñan
}

// conversationView es una conversación de la lista.
type conversationView struct {
	Number    int64
	Name      string // su primera pregunta, recortada
	LastAsked time.Time
}

// deletionView es la confirmación de un borrado.
type deletionView struct {
	Conversation            string // la que borra; vacío: todas
	Action, Warning, Button string
}

// deletion confirma el borrado de la conversación number. Sin ella (0) no lleva
// dirección: nunca puede borrar otra cosa.
func deletion(number int64) deletionView {
	v := deletionView{Warning: "No se puede deshacer.", Button: "Sí, borrar"}
	if number != 0 {
		v.Conversation = strconv.FormatInt(number, 10)
		v.Action = "/ask/" + v.Conversation + "/delete"
	}
	return v
}

// fullDeletion confirma el borrado de todas.
func fullDeletion() deletionView {
	return deletionView{Action: "/ask/delete", Warning: "Se borran todas y no se puede deshacer.", Button: "Sí, borrarlas todas"}
}

// recentLimit es cuántas conversaciones se enseñan sin pedirlas todas.
const recentLimit = 30

// nameLimit es cuántos caracteres de su primera pregunta nombran una conversación.
const nameLimit = 120

// fragmentView es un Fragmento consultado.
type fragmentView struct {
	Number                                int
	Title, Breadcrumb, Source, Path, Href string
}

func (s *server) askView(source string) *askView {
	v := &askView{Source: source}
	if info := s.lib.Librarian(); info.Provider != "none" {
		v.Provider, v.Model = presentationOf(library.Provider{ID: info.Provider}).Name, info.Model
	}
	for _, src := range s.lib.Config().Sources {
		v.Sources = append(v.Sources, src.Name)
	}
	return v
}

func (s *server) askPage(w http.ResponseWriter, r *http.Request) {
	if v, ok := s.newAsk(w, r, r.URL.Query().Get("source")); ok {
		s.renderAsk(w, r, v)
	}
}

// savedConversation es /ask/<número>: lo guardado, para leerlo y seguir.
func (s *server) savedConversation(w http.ResponseWriter, r *http.Request) {
	var saved []library.SavedTurn
	number, err := strconv.ParseInt(r.PathValue("number"), 10, 64)
	if err != nil {
		err = library.ErrNotFound
	} else {
		saved, err = s.lib.SavedTurns(r.Context(), number)
	}
	if errors.Is(err, library.ErrNotFound) {
		s.renderNotFound(w, r, "Esta conversación no existe.")
		return
	}
	readErr := err
	v, ok := s.newAsk(w, r, r.URL.Query().Get("source"))
	if !ok {
		return
	}
	if readErr != nil {
		// No se sabe si existe: se avisa como en la lista, y se puede preguntar.
		log.Printf("web: conversation: %v", readErr)
		v.History = &historyView{Unreadable: true}
		s.renderAsk(w, r, v)
		return
	}
	for _, t := range saved {
		turn, err := s.savedTurn(r.Context(), t)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		v.Turns = append(v.Turns, turn)
	}
	v.Number = number
	s.renderAsk(w, r, v)
}

// deleteConversation borra una conversación.
func (s *server) deleteConversation(w http.ResponseWriter, r *http.Request) {
	number, err := strconv.ParseInt(r.PathValue("number"), 10, 64)
	if err != nil {
		s.renderNotFound(w, r, "Esta conversación no existe.")
		return
	}
	s.afterDelete(w, r, s.lib.DeleteConversation(r.Context(), number))
}

// deleteConversations borra todas las conversaciones.
func (s *server) deleteConversations(w http.ResponseWriter, r *http.Request) {
	s.afterDelete(w, r, s.lib.DeleteConversations(r.Context()))
}

// afterDelete vuelve a /ask, o responde con el fallo del borrado.
func (s *server) afterDelete(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		// htmx dejaría en la barra la dirección del borrado, que solo admite POST.
		w.Header().Set("HX-Push-Url", "false")
		// Puede haber borrado a medias (sin limpiar el archivo): no dice cómo ha quedado.
		s.failure(w, r, err, "No se ha podido completar el borrado.")
		return
	}
	http.Redirect(w, r, "/ask", http.StatusSeeOther)
}

// askPanel es el contenido del panel flotante: preguntar, sin la página.
func (s *server) askPanel(w http.ResponseWriter, r *http.Request) {
	if v, ok := s.newAsk(w, r, r.URL.Query().Get("source")); ok {
		v.IDPrefix = "panel-"
		s.renderPartial(w, "ask-body", &pageData{Ask: v})
	}
}

// newAsk prepara la vista sin ninguna pregunta en curso. Si no puede, responde con el error.
func (s *server) newAsk(w http.ResponseWriter, r *http.Request, source string) (*askView, bool) {
	v := s.askView(source)
	st, err := s.lib.Status(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return nil, false
	}
	v.TextOnly = !st.Embeddings.Enabled || st.Embeddings.Embedded == 0
	return v, true
}

// streamType pide la Respuesta mientras se escribe: un askUpdate por línea.
const streamType = "application/x-ndjson"

// askUpdate es el estado de la respuesta en un momento dado. Sus trozos de HTML
// son los mismos que pinta la página sin JavaScript.
type askUpdate struct {
	Result string `json:"result"` // interior de la sección de la respuesta
	Notice string `json:"notice"` // avisos sobre la búsqueda
	Done   bool   `json:"done"`
	// Conversation es en la que se ha guardado la Respuesta; solo en la última línea.
	Conversation int64 `json:"conversation,omitempty"`
}

func (s *server) ask(w http.ResponseWriter, r *http.Request) {
	v, ok := s.newAsk(w, r, r.PostFormValue("source"))
	if !ok {
		return
	}
	question := strings.TrimSpace(r.PostFormValue("question"))
	conversation, turns, err := s.readConversation(r.Context(), r.PostForm["turn"])
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	v.Turns = turns
	// Lo que no sea un número no es ninguna conversación: se empieza otra.
	v.Number, _ = strconv.ParseInt(r.PostFormValue("conversation"), 10, 64)
	if v.Provider == "" || question == "" {
		s.renderAsk(w, r, v)
		return
	}
	var filters []library.Filter
	if v.Source != "" {
		filters = append(filters, library.Source(v.Source))
	}
	// show pone la pregunta en curso al final de la Conversación.
	n := len(v.Turns)
	show := func(a library.Answer, writing bool) {
		v.TextOnly = a.TextOnly
		v.Turns = append(v.Turns[:n], s.turnOf(answered(question, a), a.HTML, library.RetrievedHrefs(a.Passages), writing))
	}
	stream := r.Header.Get("Accept") == streamType
	var progress library.Progress
	var written library.Answer // lo que ya se ha enviado de la Respuesta
	if stream {
		progress = func(a library.Answer) {
			written = a
			show(a, true)
			s.sendUpdate(w, r, v)
		}
	}
	a, err := s.lib.Ask(r.Context(), question, library.Conversation{Number: v.Number, Turns: conversation}, progress, filters...)
	if r.Context().Err() != nil {
		return // quien preguntaba ha parado o se ha ido
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	// Un fallo a media Respuesta conserva lo escrito.
	if a.Cause != "" {
		a.HTML, a.Reply = written.HTML, written.Reply
		v.Question = question // para volver a preguntarla
	}
	show(a, false)
	if a.SavedIn != 0 {
		v.Number, v.SavedIn = a.SavedIn, a.SavedIn
	}
	if stream {
		s.sendUpdate(w, r, v)
		return
	}
	if a.SavedIn != 0 {
		// Con su dirección, recargar no vuelve a preguntar.
		to := "/ask/" + strconv.FormatInt(a.SavedIn, 10)
		if v.Source != "" {
			to += "?" + url.Values{"source": {v.Source}}.Encode()
		}
		http.Redirect(w, r, to, http.StatusSeeOther)
		return
	}
	s.renderAsk(w, r, v)
}

// sendUpdate envía el estado de v como una línea y no la deja en el búfer.
func (s *server) sendUpdate(w http.ResponseWriter, r *http.Request, v *askView) {
	turn := v.Turns[len(v.Turns)-1]
	u := askUpdate{Done: !turn.Writing}
	if u.Done {
		u.Conversation = v.SavedIn
	}
	for _, part := range []struct {
		name string
		data any
		out  *string
	}{{"result", turn, &u.Result}, {"notice", &pageData{Ask: v}, &u.Notice}} {
		name, out := part.name, part.out
		var buf bytes.Buffer
		if err := s.pages["ask"].ExecuteTemplate(&buf, name, part.data); err != nil {
			log.Printf("web: template %s: %v", name, err)
			return // el flujo acaba sin Done: la página lo da por fallido
		}
		*out = buf.String()
	}
	w.Header().Set("Content-Type", streamType)
	w.Header().Set("Vary", "Accept")
	// Un fallo al escribir es que se han ido: el contexto de la petición lo dice.
	_ = json.NewEncoder(w).Encode(u)
	_ = http.NewResponseController(w).Flush()
}

func (s *server) renderAsk(w http.ResponseWriter, r *http.Request, v *askView) {
	// Solo la página sin ninguna conversación abierta las lista.
	if len(v.Turns) == 0 && v.History == nil {
		v.History = s.history(r)
	}
	data := &pageData{Ask: v}
	s.withTree(r, data, "", "")
	s.render(w, r, http.StatusOK, "ask", data)
}

// history lee las conversaciones guardadas. Un fallo no impide preguntar: la
// página avisa en su lugar y el detalle va al registro.
func (s *server) history(r *http.Request) *historyView {
	items, err := s.lib.Conversations(r.Context())
	if err != nil {
		log.Printf("web: conversations: %v", err)
		return &historyView{Unreadable: true}
	}
	v := &historyView{}
	if len(items) > recentLimit && r.URL.Query().Get("all") == "" {
		items, v.More = items[:recentLimit], true
	}
	for _, c := range items {
		name := c.Question
		if r := []rune(name); len(r) > nameLimit {
			name = string(r[:nameLimit]) + "…"
		}
		v.Items = append(v.Items, conversationView{Number: c.Number, Name: name, LastAsked: c.LastAsked})
	}
	return v
}
