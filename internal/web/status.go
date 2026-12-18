package web

import (
	"bytes"
	"log"
	"net/http"
)

// status devuelve el parcial con el estado del índice. La página lo pide al
// cargar y el propio parcial se vuelve a pedir cada pocos segundos (polling de
// htmx), de modo que el contador de embeddings pendientes avanza solo.
func (s *server) status(w http.ResponseWriter, r *http.Request) {
	st, err := s.lib.Status(r.Context())
	if err != nil {
		log.Printf("web: status: %v", err)
		http.Error(w, "error interno", http.StatusInternalServerError)
		return
	}
	var buf bytes.Buffer
	if err := s.pages["status"].ExecuteTemplate(&buf, "status", st); err != nil {
		log.Printf("web: template status: %v", err)
		http.Error(w, "error interno", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Sparck", "1") // permite a otra instancia reconocer a Sparck en esta dirección
	_, _ = buf.WriteTo(w)
}
