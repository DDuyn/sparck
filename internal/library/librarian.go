package library

import (
	"context"
	"errors"

	"github.com/dduyn/sparck/internal/librarian"
	"github.com/dduyn/sparck/internal/model"
	"github.com/dduyn/sparck/internal/provider"
)

// librarianRequest es la configuración del Bibliotecario como la entiende el
// paquete provider.
func librarianRequest(c LibrarianConfig, typed string) provider.Request {
	return provider.Request{
		Section: "librarian", Adapter: c.Provider, Endpoint: c.Endpoint, Model: c.Model,
		KeyEnv: c.APIKeyEnv, KeyRef: c.APIKeyRef, TypedKey: typed,
	}
}

// librarianSettings resuelve y valida la sección librarian. El error no es un
// *EmbeddingsError: no corresponde a ningún campo del formulario de embeddings.
func librarianSettings(c LibrarianConfig, keys provider.Keys) (provider.Settings, error) {
	s, err := keys.Validate("", librarianRequest(c, ""))
	if err != nil {
		return s, notAField(err)
	}
	return s, nil
}

// Answer es lo que el Bibliotecario contesta a una pregunta.
type Answer = librarian.Answer

// Passage es un Fragmento consultado por el Bibliotecario.
type Passage = model.Passage

// Progress recibe la Respuesta mientras se escribe.
type Progress = librarian.Progress

// Turn es una pregunta anterior de la Conversación y lo que el modelo contestó.
type Turn = librarian.Turn

// Conversation es la conversación en la que se pregunta.
type Conversation = librarian.Conversation

// SavedTurn es una pregunta guardada de una conversación y su Respuesta.
type SavedTurn = model.SavedTurn

// SavedTurns devuelve lo guardado de la conversación number, o ErrNotFound.
func (l *Library) SavedTurns(ctx context.Context, number int64) ([]SavedTurn, error) {
	if l.conversations == nil {
		return nil, errNoHistory
	}
	return l.conversations.Turns(ctx, number)
}

// ConversationSummary es una conversación guardada tal como se lista.
type ConversationSummary = model.ConversationSummary

// errNoHistory indica que el archivo de conversaciones no se ha podido abrir.
var errNoHistory = errors.New("library: conversations file is not open")

// Conversations devuelve las conversaciones guardadas, la de Respuesta más
// reciente primero.
func (l *Library) Conversations(ctx context.Context) ([]ConversationSummary, error) {
	if l.conversations == nil {
		return nil, errNoHistory
	}
	return l.conversations.List(ctx)
}

// DeleteConversation borra lo guardado de la conversación number; si no existe,
// no es un error.
func (l *Library) DeleteConversation(ctx context.Context, number int64) error {
	if l.conversations == nil {
		return errNoHistory
	}
	return l.conversations.Delete(ctx, number)
}

// DeleteConversations borra todas las conversaciones guardadas.
func (l *Library) DeleteConversations(ctx context.Context) error {
	if l.conversations == nil {
		return errNoHistory
	}
	return l.conversations.DeleteAll(ctx)
}

// RenderAnswer es el HTML de una Respuesta ya escrita, con las Citas a hrefs
// (ver CitationHrefs).
func RenderAnswer(reply string, hrefs []string) (string, error) {
	return librarian.Render(reply, hrefs)
}

// CitationHrefs son los destinos de las Citas de una Respuesta ya contestada:
// vacío el de un Documento que ya no está en la biblioteca.
func (l *Library) CitationHrefs(ctx context.Context, passages []Passage) ([]string, error) {
	return l.asker.CitationHrefs(ctx, passages)
}

// RetrievedHrefs son los destinos de las Citas a Fragmentos recién recuperados,
// cuyos Documentos están todos en la biblioteca.
func RetrievedHrefs(passages []Passage) []string { return librarian.Hrefs(passages) }

// LibrarianInfo dice quién responde las preguntas.
type LibrarianInfo struct {
	Provider string // id del catálogo; "none" sin Proveedor
	Model    string
}

// Librarian devuelve el Proveedor y el modelo vigentes del Bibliotecario.
func (l *Library) Librarian() LibrarianInfo {
	s := l.librarianSettings()
	p, _ := provider.ProviderOf(s.Adapter, s.Endpoint)
	return LibrarianInfo{Provider: p.ID, Model: s.Model}
}

// ErrNoLibrarian indica que el Bibliotecario no tiene Proveedor.
var ErrNoLibrarian = errors.New("librarian: no provider selected")

// Ask pregunta al Bibliotecario sobre los Documentos que cumplen los filtros.
// El fallo del Proveedor va en Answer.Cause, no en el error. progress, si no es
// nil, recibe la Respuesta mientras se escribe. La Respuesta terminada se guarda
// en la conversación c (ver Answer.SavedIn).
func (l *Library) Ask(ctx context.Context, question string, c Conversation, progress Progress, filters ...Filter) (Answer, error) {
	s := l.librarianSettings()
	if s.Adapter == "none" {
		return Answer{}, ErrNoLibrarian
	}
	var f model.Filters
	for _, apply := range filters {
		apply(&f)
	}
	return l.asker.Ask(ctx, s, question, c, f, progress)
}

func (l *Library) librarianSettings() provider.Settings {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.librarian
}
