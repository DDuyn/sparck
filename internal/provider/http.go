package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	// OllamaEndpoint y OpenAIEndpoint son los endpoints por defecto de sus
	// adaptadores: la única fuente, también para la interfaz.
	OllamaEndpoint = "http://localhost:11434"
	OpenAIEndpoint = "https://api.openai.com/v1"
)

var (
	httpClient = &http.Client{Timeout: 2 * time.Minute}
	// unboundedClient no limita cuánto dura la petición: lo decide su contexto.
	unboundedClient = &http.Client{}
)

// Client habla HTTP con un Proveedor. Sus errores se reconocen con errors.Is
// como las causas de este paquete.
type Client struct {
	Section string // encabeza los errores (ver Settings.Section)
	APIKey  string // vacía: sin cabecera Authorization
	// Unbounded quita el tiempo máximo: quien llama vigila con el contexto.
	Unbounded bool
}

// httpError es una respuesta que no es 2xx. Se reconoce como ErrUnauthorized o
// ErrModelNotFound según el estado.
type httpError struct {
	Status int
	msg    string
}

func (e *httpError) Error() string { return e.msg }

func (e *httpError) Is(target error) bool {
	switch target {
	case ErrUnauthorized:
		return e.Status == http.StatusUnauthorized || e.Status == http.StatusForbidden
	case ErrModelNotFound:
		return e.Status == http.StatusNotFound || (e.Status == http.StatusBadRequest && strings.Contains(strings.ToLower(e.msg), "model"))
	}
	return false
}

// unreachableError es un fallo de red: sin conexión, DNS, rechazo o tiempo agotado.
type unreachableError struct {
	section string
	err     error
}

func (e *unreachableError) Error() string        { return e.section + ": " + e.err.Error() }
func (e *unreachableError) Unwrap() error        { return e.err }
func (e *unreachableError) Is(target error) bool { return target == ErrUnreachable }

// PostJSON envía body como JSON y decodifica la respuesta en out. Cualquier
// estado que no sea 2xx es un error que incluye el código y el arranque del
// cuerpo, para que quien llama degrade y el estado lo muestre.
func (c Client) PostJSON(ctx context.Context, url string, body, out any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	return c.doJSON(ctx, http.MethodPost, url, bytes.NewReader(raw), out)
}

// GetJSON pide url y decodifica la respuesta en out (ver PostJSON).
func (c Client) GetJSON(ctx context.Context, url string, out any) error {
	return c.doJSON(ctx, http.MethodGet, url, nil, out)
}

func (c Client) doJSON(ctx context.Context, method, url string, body io.Reader, out any) error {
	resp, err := c.Send(ctx, method, url, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("%s: decode response from %s: %w", c.Section, url, err)
	}
	return nil
}

// Send hace la petición (body, si lo hay, es JSON) y devuelve la respuesta 2xx
// con el cuerpo abierto, que cierra quien llama. Toda la petición, lectura del
// cuerpo incluida, tiene un tiempo máximo de 2 minutos, salvo con Unbounded.
func (c Client) Send(ctx context.Context, method, url string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	hc := httpClient
	if c.Unbounded {
		hc = unboundedClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, &unreachableError{c.Section, err}
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		defer resp.Body.Close()
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, &httpError{Status: resp.StatusCode, msg: fmt.Sprintf("%s: %s returned HTTP %d: %s", c.Section, url, resp.StatusCode, strings.TrimSpace(string(msg)))}
	}
	return resp, nil
}

// BaseURL es endpoint (o def, si está vacío) sin la barra final.
func BaseURL(endpoint, def string) string {
	if endpoint == "" {
		endpoint = def
	}
	return strings.TrimRight(endpoint, "/")
}
