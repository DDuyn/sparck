package provider

import "errors"

// Causas con las que falla una prueba de conexión o un listado de modelos; se
// reconocen con errors.Is.
var (
	ErrUnreachable   = errors.New("provider: unreachable")
	ErrUnauthorized  = errors.New("provider: the API key was rejected")
	ErrModelNotFound = errors.New("provider: unknown model")
	ErrNoModelList   = errors.New("provider: models cannot be listed")
)

// Cause es la causa clasificada de un fallo del Proveedor: un conjunto cerrado.
// Es lo único del error que sale de la biblioteca (el texto puede traer una
// clave).
type Cause string

const (
	CauseUnreachable   Cause = "unreachable"     // sin conexión
	CauseUnauthorized  Cause = "unauthorized"    // clave rechazada
	CauseModelNotFound Cause = "model-not-found" // modelo inexistente
	CauseOther         Cause = "other"           // cualquier otro error
)

// Classify clasifica err; nil no tiene causa.
func Classify(err error) Cause {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrUnreachable):
		return CauseUnreachable
	case errors.Is(err, ErrUnauthorized):
		return CauseUnauthorized
	case errors.Is(err, ErrModelNotFound):
		return CauseModelNotFound
	}
	return CauseOther
}
