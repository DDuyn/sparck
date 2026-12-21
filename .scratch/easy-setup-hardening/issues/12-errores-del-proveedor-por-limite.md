# 12: Distinguir el límite de uso de una clave rechazada

**What to build:** `internal/embedding/http.go:33` trata 401 y 403 como «clave rechazada», así que un 403 por límite de uso (GitHub Models) se muestra como clave mal puesta. Un 429 cae en el error genérico. Además, sigue abierta la pregunta de la spec de `easy-setup`: los límites de GitHub Models con Copilot Business. El README y `PRODUCT.md` solo dicen que «son más altos».

**Origen:** retro, hallazgo 11 (baja). Comentario del ticket 06.

**Blocked by:** —

**Status:** ready-for-agent

- [ ] Comprobar en la documentación oficial de GitHub Models qué códigos y cuerpos devuelve al superar el límite, y sus límites con Copilot Business.
- [ ] «Probar conexión» (y `/status`, si el ticket 02 ya está hecho) dicen «límite de uso alcanzado» en castellano en esos casos.
- [ ] Tests contra `httptest.Server` con 403 por límite y con 429.
- [ ] README y `PRODUCT.md` con los límites confirmados, o sin la afirmación si no se pueden confirmar.
