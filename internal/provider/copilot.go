package provider

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	copilot "github.com/microsoft/copilot-sdk/go/v2"
	"github.com/microsoft/copilot-sdk/go/v2/rpc"
)

const (
	// copilotPathEnv es la variable, la misma del SDK, con la ruta del programa
	// cuando no está en el PATH.
	copilotPathEnv = "COPILOT_CLI_PATH"
	// copilotAuto deja que Copilot elija el modelo; vale en todos los planes.
	copilotAuto = "auto"
	// copilotTurnLimit sustituye al minuto por defecto del SDK: quien da por
	// caído al Proveedor es quien llama, según lo que calle.
	copilotTurnLimit = 24 * time.Hour
	// copilotCleanup es lo que se espera al borrar una sesión ya acabada.
	copilotCleanup = 2 * time.Second
)

// copilotRun es el programa de Copilot en marcha, en una carpeta temporal propia.
type copilotRun struct {
	client *copilot.Client
	dir    string
}

// startCopilot arranca el programa «copilot» de la persona como proceso aparte y
// comprueba que ha iniciado sesión. Hay que cerrarlo con close.
//
// No usa ModeEmpty, el modo sin herramientas del SDK: desactiva el llavero del
// sistema, donde está la sesión. Lo que ese modo apaga se apaga en Ask.
func startCopilot(ctx context.Context) (*copilotRun, error) {
	path := os.Getenv(copilotPathEnv)
	if path == "" {
		var err error
		if path, err = exec.LookPath("copilot"); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrUnreachable, err)
		}
	}
	dir, err := os.MkdirTemp("", "sparck-copilot-")
	if err != nil {
		return nil, err
	}
	r := &copilotRun{dir: dir, client: copilot.NewClient(&copilot.ClientOptions{
		Mode:    copilot.ModeCodingAgent,
		Runtime: copilot.SpawnedStdioConnection{Path: path, WorkingDirectory: dir},
	})}
	if err := r.client.Start(ctx); err != nil {
		r.close(ctx)
		return nil, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	auth, err := r.client.GetAuthStatus(ctx)
	if err == nil && !auth.IsAuthenticated {
		err = ErrUnauthorized
	}
	if err != nil {
		r.close(ctx)
		return nil, err
	}
	return r, nil
}

// close cierra el programa y borra su carpeta. Le pide que acabe y lo espera,
// para que cierre también los procesos que haya abierto; si ctx se ha cancelado
// o no hace caso, lo mata.
func (r *copilotRun) close(ctx context.Context) {
	if ctx.Err() != nil || r.client.Stop() != nil {
		r.client.ForceStop()
	}
	// En Windows no se puede borrar hasta que el proceso muerto la suelta.
	for range 20 {
		if os.RemoveAll(r.dir) == nil {
			return
		}
		time.Sleep(copilotCleanup / 20)
	}
}

// AskCopilot pide a Copilot una respuesta a prompt con la instrucción system.
// El modelo no tiene herramientas ni acceso a archivos. alive recibe lo escrito
// hasta el momento cada vez que Copilot da señales de vida, aunque no haya
// cambiado; se llama desde esta misma goroutine.
func AskCopilot(ctx context.Context, model, system, prompt string, alive func(text string)) (string, error) {
	r, err := startCopilot(ctx)
	if err != nil {
		return "", err
	}
	defer r.close(ctx)
	alive("")

	off := copilot.Bool(false)
	session, err := r.client.CreateSession(ctx, &copilot.CreateSessionOptions{
		ClientName:            "sparck",
		Model:                 model,
		WorkingDirectory:      r.dir,
		ConfigDirectory:       r.dir, // ni lee la configuración de la persona ni deja nada en ella
		EnableConfigDiscovery: off,
		SystemMessage:         &copilot.SystemMessageConfig{Mode: "replace", Content: system},
		// Vacía, no nil: nil son todas las herramientas.
		Tools: copilot.SessionToolOptions{AvailableTools: []string{}},
		Permissions: copilot.SessionPermissionOptions{OnRequest: func(copilot.PermissionRequest, copilot.PermissionInvocation) (rpc.PermissionDecision, error) {
			return &rpc.PermissionDecisionReject{}, nil
		}},
		Skills:       copilot.SessionSkillOptions{Enabled: off},
		Hooks:        copilot.SessionHookOptions{EnableRepositoryHooks: off, EnableHostHooks: off},
		Git:          copilot.SessionGitOptions{EnableHostGitOperations: off},
		Extensions:   copilot.SessionExtensionOptions{Enabled: off},
		Experiments:  copilot.SessionExperimentOptions{EnableExperimentalMode: off},
		GitHub:       copilot.SessionGitHubOptions{TelemetryEnabled: off},
		Instructions: copilot.CreateSessionInstructionOptions{SkipCustomInstructions: copilot.Bool(true), OnDemandDiscovery: off},
		State: copilot.SessionStateOptions{
			SkipEmbeddingRetrieval:  copilot.Bool(true),
			EnableCrossSessionStore: off,
			Memory:                  &copilot.MemoryConfiguration{Enabled: false},
			InfiniteSessions:        &copilot.InfiniteSessionConfig{Enabled: off},
		},
		Events: copilot.SessionEventOptions{Streaming: copilot.Bool(true)},
	})
	if err != nil {
		return "", copilotError(err, "")
	}
	defer func() {
		// También si se ha cancelado: la pregunta y los Fragmentos no se quedan.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), copilotCleanup)
		defer cancel()
		_ = r.client.DeleteSession(ctx, session.SessionID)
	}()

	turn := newCopilotTurn()
	defer session.On(turn.handle)()
	sendCtx, cancel := context.WithTimeout(ctx, copilotTurnLimit)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := session.SendAndWait(sendCtx, copilot.MessageOptions{Prompt: prompt})
		done <- err
	}()
	for {
		select {
		case <-turn.changed:
			alive(turn.text())
		case err := <-done:
			if err != nil {
				return "", copilotError(err, turn.failure())
			}
			text := turn.text()
			alive(text)
			return text, nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
}

// copilotTurn junta lo que Copilot va contestando. El SDK llama a handle desde
// sus goroutines.
type copilotTurn struct {
	changed chan struct{} // hay novedades; como mucho una pendiente

	mu    sync.Mutex
	order []string          // mensajes, en el orden en que empezaron
	parts map[string]string // lo escrito de cada uno
	kind  string            // tipo del fallo, si lo hay
}

func newCopilotTurn() *copilotTurn {
	return &copilotTurn{changed: make(chan struct{}, 1), parts: map[string]string{}}
}

func (t *copilotTurn) handle(e copilot.SessionEvent) {
	if e.AgentID != nil && *e.AgentID != "" {
		return // un subagente
	}
	t.mu.Lock()
	switch d := e.Data.(type) {
	case *copilot.AssistantMessageDeltaData:
		t.set(d.MessageID, t.parts[d.MessageID]+d.DeltaContent)
	case *copilot.AssistantMessageData:
		t.set(d.MessageID, d.Content) // el mensaje entero manda sobre sus tramos
	case *copilot.SessionErrorData:
		t.kind = d.ErrorType
	}
	t.mu.Unlock()
	select {
	case t.changed <- struct{}{}:
	default:
	}
}

func (t *copilotTurn) set(id, text string) {
	if _, ok := t.parts[id]; !ok {
		t.order = append(t.order, id)
	}
	t.parts[id] = text
}

func (t *copilotTurn) text() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	var b strings.Builder
	for _, id := range t.order {
		b.WriteString(t.parts[id])
	}
	return b.String()
}

func (t *copilotTurn) failure() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.kind
}

// copilotError da a err su causa. kind es el tipo de fallo que dijo la sesión;
// vacío si no llegó a decirlo.
func copilotError(err error, kind string) error {
	var answered *copilot.RPCError
	switch {
	case kind == "authentication", kind == "authorization", kind == "policy":
		return fmt.Errorf("%w: %w", ErrUnauthorized, err)
	case kind != "":
		return err
	case !errors.As(err, &answered):
		return fmt.Errorf("%w: %w", ErrUnreachable, err) // el programa ha acabado o no contesta
	case strings.Contains(strings.ToLower(answered.Message), "model"):
		return fmt.Errorf("%w: %w", ErrModelNotFound, err)
	}
	return err
}

// listCopilot devuelve los modelos que la cuenta puede usar, siempre con «auto».
func listCopilot(ctx context.Context, _ Settings) ([]string, error) {
	r, err := startCopilot(ctx)
	if err != nil {
		return nil, err
	}
	defer r.close(ctx)
	models, err := r.client.ListModels(ctx)
	if err != nil {
		return nil, err
	}
	out := []string{copilotAuto}
	for _, m := range models {
		if m.ID != copilotAuto {
			out = append(out, m.ID)
		}
	}
	return out, nil
}
