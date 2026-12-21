package web

import (
	"net"
	"net/http"
	"net/url"
	"strings"
)

// protect rechaza las peticiones que una web ajena podría provocar desde el
// navegador del usuario:
//   - Host distinto de la dirección del servidor (DNS rebinding): 403.
//   - Peticiones que no son GET/HEAD/OPTIONS sin Origin (o, en su defecto,
//     Referer) propio (CSRF): 403.
func protect(addr string, next http.Handler) http.Handler {
	allowed := allowedHosts(addr)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowed[strings.ToLower(r.Host)] {
			http.Error(w, "host no permitido", http.StatusForbidden)
			return
		}
		if !isReadOnly(r.Method) && !ownOrigin(r, allowed) {
			http.Error(w, "origen no permitido", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isReadOnly(method string) bool {
	return method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions
}

// allowedHosts son los valores válidos de Host: la dirección del servidor y,
// si escucha en el bucle local (o en todas las interfaces), sus alias con el
// mismo puerto.
func allowedHosts(addr string) map[string]bool {
	out := map[string]bool{strings.ToLower(addr): true}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return out
	}
	ip := net.ParseIP(host)
	if host == "localhost" || host == "" || (ip != nil && (ip.IsLoopback() || ip.IsUnspecified())) {
		for _, h := range []string{"localhost", "127.0.0.1", "::1"} {
			out[strings.ToLower(net.JoinHostPort(h, port))] = true
		}
	}
	return out
}

// ownOrigin comprueba Origin o, si falta, Referer. Sin ninguno de los dos, no
// se puede saber de dónde viene la petición: se rechaza.
func ownOrigin(r *http.Request, allowed map[string]bool) bool {
	raw := r.Header.Get("Origin")
	if raw == "" {
		raw = r.Header.Get("Referer")
	}
	if raw == "" {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" {
		return false
	}
	return allowed[strings.ToLower(u.Host)]
}

// isLoopback dice si remoteAddr (host:puerto) es del propio ordenador.
func isLoopback(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
