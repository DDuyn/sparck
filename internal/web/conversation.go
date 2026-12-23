package web

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"html/template"
	"log"

	"github.com/dduyn/sparck/internal/library"
)

// turnState es una pregunta de la Conversación tal como viaja en la página: el navegador
// la devuelve con la siguiente para que se entienda. Lo que envía no se guarda.
type turnState struct {
	Question  string            `json:"q"`
	Reply     string            `json:"a,omitempty"` // texto del modelo, sin pintar
	Fragments []library.Passage `json:"f,omitempty"` // sin su contenido
	Cause     library.Cause     `json:"cause,omitempty"`
	Stopped   bool              `json:"stopped,omitempty"` // no llegó a terminar
	Foreign   bool              `json:"foreign,omitempty"` // la pregunta es ajena
	Unsaved   bool              `json:"unsaved,omitempty"` // la Respuesta no se pudo guardar
}

// turnView es una pregunta de la Conversación y lo contestado.
type turnView struct {
	Question  string
	State     string        // turnState codificado
	Answer    template.HTML // vacío sin Problem, Writing ni Stopped: no lo encuentra
	Foreign   bool          // sin Answer porque la pregunta es ajena
	Problem   string        // el Proveedor falló: causa y ayuda
	Writing   bool          // la Respuesta aún no ha terminado
	Stopped   bool
	Unsaved   bool
	Outcome   string // cómo ha terminado, para el Personaje; vacío mientras se escribe
	Fragments []fragmentView
}

// Los desenlaces de una pregunta.
const (
	outcomeFound       = "found"       // Respuesta con Citas
	outcomeNone        = "none"        // no lo encuentra
	outcomeFailed      = "failed"      // el Proveedor falló, aunque quede texto a medias
	outcomeInterrupted = "interrupted" // no llegó a terminar
)

// outcome es el desenlace de una pregunta ya contestada.
func (v turnView) outcome() string {
	switch {
	case v.Problem != "":
		return outcomeFailed
	case v.Stopped:
		return outcomeInterrupted
	case v.Answer != "":
		return outcomeFound
	}
	return outcomeNone
}

// turnOf pinta un estado. html es el de su Respuesta y hrefs, los destinos de sus
// Fragmentos, vacío el que ya no se puede enlazar.
func (s *server) turnOf(t turnState, html string, hrefs []string, writing bool) turnView {
	// html sale de render.Answer, que no deja HTML, imágenes ni enlaces del modelo.
	v := turnView{Question: t.Question, Answer: template.HTML(html), Writing: writing, Stopped: t.Stopped && !writing, Foreign: t.Foreign, Unsaved: t.Unsaved}
	if t.Cause != "" {
		info := s.lib.Librarian()
		p, _ := library.Lookup(info.Provider)
		v.Problem = failureText(t.Cause, p, info.Model)
	}
	// Los de una pregunta ajena no tienen que ver con ella: no se enseñan. Sin
	// Respuesta y sin haber terminado, aún puede resultar ajena.
	undecided := html == "" && (writing || t.Stopped)
	if !t.Foreign && !undecided {
		for i, p := range t.Fragments {
			v.Fragments = append(v.Fragments, fragmentView{
				Number: i + 1, Title: p.Title, Breadcrumb: p.Breadcrumb, Source: p.Source, Path: p.Path,
				Href: hrefs[i],
			})
		}
	}
	if !writing {
		v.Outcome = v.outcome()
	}
	// Si se corta a medias, lo que queda en la página está interrumpido.
	t.Stopped = t.Stopped || writing
	raw, err := json.Marshal(t)
	if err != nil {
		log.Printf("web: turn: %v", err)
	}
	// En base64: la página no lleva a la vista el texto crudo del modelo.
	v.State = base64.StdEncoding.EncodeToString(raw)
	return v
}

// answered es el estado de la pregunta con lo que el Bibliotecario ha contestado.
func answered(question string, a library.Answer) turnState {
	t := turnState{Question: question, Reply: a.Reply, Cause: a.Cause, Foreign: a.Foreign, Unsaved: a.Unsaved}
	for _, p := range a.Passages {
		p.Content = ""
		t.Fragments = append(t.Fragments, p)
	}
	return t
}

// pastTurn pinta una pregunta ya contestada: sus Citas a Documentos que ya no
// están salen sin enlace.
func (s *server) pastTurn(ctx context.Context, t turnState) (turnView, error) {
	hrefs, err := s.lib.CitationHrefs(ctx, t.Fragments)
	if err != nil {
		return turnView{}, err
	}
	html, err := library.RenderAnswer(t.Reply, hrefs)
	if err != nil {
		log.Printf("web: turn: %v", err)
	}
	return s.turnOf(t, html, hrefs, false), nil
}

// savedTurn pinta una pregunta guardada.
func (s *server) savedTurn(ctx context.Context, t library.SavedTurn) (turnView, error) {
	return s.pastTurn(ctx, turnState{Question: t.Question, Reply: t.Reply, Fragments: t.Passages})
}

// readConversation lee la Conversación que trae la página: sus estados, para preguntar, y
// sus vistas, para volver a pintarlo. Lo que no se entiende se descarta.
func (s *server) readConversation(ctx context.Context, fields []string) (conversation []library.Turn, views []turnView, err error) {
	for _, field := range fields {
		var t turnState
		raw, err := base64.StdEncoding.DecodeString(field)
		if err != nil || json.Unmarshal(raw, &t) != nil || t.Question == "" {
			continue
		}
		view, err := s.pastTurn(ctx, t)
		if err != nil {
			return nil, nil, err
		}
		conversation = append(conversation, library.Turn{Question: t.Question, Reply: t.Reply})
		views = append(views, view)
	}
	return conversation, views, nil
}
