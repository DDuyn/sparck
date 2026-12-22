// Package generation habla con los Proveedores de generación (Ollama,
// compatibles con OpenAI y GitHub Copilot): envía una conversación y recibe el texto del modelo
// en streaming. Lo común de los Proveedores está en el paquete provider.
package generation

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/dduyn/sparck/internal/provider"
)

// Message es un turno de la conversación con el modelo.
type Message struct {
	Role    string `json:"role"` // "system" o "user"
	Content string `json:"content"`
}

// ollamaContextSize es el contexto que se pide a Ollama: sin él usa uno corto y
// recorta los Fragmentos en silencio.
const ollamaContextSize = 8192

// Generate devuelve el texto completo con el que el modelo de s contesta a
// messages. Una respuesta que se corta o que trae un error a medias es un fallo,
// y también que el Proveedor calle más de silence; no hay máximo para el total.
// progress, si no es nil, recibe lo escrito hasta el momento tras cada tramo.
// Los errores se clasifican con provider.Classify.
func Generate(ctx context.Context, s provider.Settings, messages []Message, silence time.Duration, progress func(text string)) (string, error) {
	p, err := provider.Resolve(s)
	if err != nil {
		return "", err
	}
	if p.Adapter == "copilot" {
		return askCopilot(ctx, s, messages, silence, progress)
	}
	body := map[string]any{"model": s.Model, "messages": messages, "stream": true}
	client := provider.Client{Section: s.Section, Unbounded: true}
	var url string
	var read func(line []byte) (delta string, done bool, err error)
	switch p.Adapter {
	case "ollama":
		url = provider.BaseURL(s.Endpoint, provider.OllamaEndpoint) + "/api/chat"
		body["options"] = map[string]any{"num_ctx": ollamaContextSize}
		read = readOllama
	case "openai":
		url = provider.BaseURL(s.Endpoint, provider.OpenAIEndpoint) + "/chat/completions"
		client.APIKey = s.APIKey
		read = readOpenAI
	default:
		return "", fmt.Errorf("%s: no provider selected", s.Section)
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	ctx, watchdog, silent, stop := watch(ctx, silence)
	defer stop()
	fail := func(err error) (string, error) {
		if context.Cause(ctx) == silent {
			err = silent
		}
		return "", fmt.Errorf("%s: %s: %w", s.Section, url, err)
	}
	resp, err := client.Send(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return fail(err)
	}
	defer resp.Body.Close()
	text, err := collect(resp.Body, func(line []byte) (string, bool, error) {
		watchdog.Reset(silence)
		return read(line)
	}, pausing(watchdog, silence, progress))
	if err != nil {
		return fail(err)
	}
	return text, nil
}

// watch cancela el contexto que devuelve, con la causa silent, si watchdog no se
// reinicia en silence. stop libera las dos cosas.
func watch(ctx context.Context, silence time.Duration) (_ context.Context, watchdog *time.Timer, silent error, stop func()) {
	ctx, cancel := context.WithCancelCause(ctx)
	silent = fmt.Errorf("%w: silent for %s", provider.ErrUnreachable, silence)
	watchdog = time.AfterFunc(silence, func() { cancel(silent) })
	return ctx, watchdog, silent, func() {
		watchdog.Stop()
		cancel(nil)
	}
}

// askCopilot es Generate con GitHub Copilot: un programa, no una API HTTP.
func askCopilot(ctx context.Context, s provider.Settings, messages []Message, silence time.Duration, progress func(string)) (string, error) {
	ctx, watchdog, silent, stop := watch(ctx, silence)
	defer stop()
	var system, prompt []string
	for _, m := range messages {
		if m.Role == "system" {
			system = append(system, m.Content)
		} else {
			prompt = append(prompt, m.Content)
		}
	}
	write := pausing(watchdog, silence, progress)
	shown := ""
	text, err := provider.AskCopilot(ctx, s.Model, strings.Join(system, "\n\n"), strings.Join(prompt, "\n\n"), func(text string) {
		watchdog.Reset(silence)
		if write != nil && text != shown {
			shown = text
			write(text)
		}
	})
	if context.Cause(ctx) == silent {
		err = silent
	}
	if err != nil {
		return "", fmt.Errorf("%s: copilot: %w", s.Section, err)
	}
	return text, nil
}

// pausing detiene watchdog mientras corre progress: un lector lento no es el
// Proveedor callado.
func pausing(watchdog *time.Timer, silence time.Duration, progress func(string)) func(string) {
	if progress == nil {
		return nil
	}
	return func(text string) {
		watchdog.Stop()
		defer watchdog.Reset(silence)
		progress(text)
	}
}

// collect junta los tramos de una respuesta en streaming, línea a línea, hasta
// la que la da por terminada.
func collect(r io.Reader, read func([]byte) (string, bool, error), progress func(string)) (string, error) {
	var out strings.Builder
	lines := bufio.NewScanner(r)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		delta, done, err := read(bytes.TrimSpace(lines.Bytes()))
		if err != nil {
			return "", err
		}
		out.WriteString(delta)
		if delta != "" && progress != nil {
			progress(out.String())
		}
		if done {
			return out.String(), nil
		}
	}
	if err := lines.Err(); err != nil {
		return "", err
	}
	return "", errors.New("the response ended before it was complete")
}

// readOllama lee una línea de /api/chat: un objeto JSON por línea.
func readOllama(line []byte) (string, bool, error) {
	if len(line) == 0 {
		return "", false, nil
	}
	var chunk struct {
		Message Message `json:"message"`
		Done    bool    `json:"done"`
		Error   string  `json:"error"`
	}
	if err := json.Unmarshal(line, &chunk); err != nil {
		return "", false, err
	}
	if chunk.Error != "" {
		return "", false, errors.New(chunk.Error)
	}
	return chunk.Message.Content, chunk.Done, nil
}

// readOpenAI lee una línea de /chat/completions: eventos «data:» que terminan en
// [DONE]; las demás líneas se ignoran.
func readOpenAI(line []byte) (string, bool, error) {
	data, ok := bytes.CutPrefix(line, []byte("data:"))
	if !ok {
		return "", false, nil
	}
	data = bytes.TrimSpace(data)
	if string(data) == "[DONE]" {
		return "", true, nil
	}
	var chunk struct {
		Choices []struct {
			Delta Message `json:"delta"`
		} `json:"choices"`
		Error any `json:"error"`
	}
	if err := json.Unmarshal(data, &chunk); err != nil {
		return "", false, err
	}
	if chunk.Error != nil {
		return "", false, fmt.Errorf("%v", chunk.Error)
	}
	if len(chunk.Choices) == 0 {
		return "", false, nil
	}
	return chunk.Choices[0].Delta.Content, false, nil
}
