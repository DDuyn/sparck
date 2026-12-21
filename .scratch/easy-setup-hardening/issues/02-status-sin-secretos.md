# 02: `/status` no muestra el texto del error del Proveedor

**What to build:** El último error del Proveedor que enseña `/status` (`internal/library/status.go:55`, `internal/web/templates/status.html:7`) incluye hasta 512 bytes del cuerpo de la respuesta (`internal/embedding/http.go:80`). Si un Proveedor repite la clave en su error, la clave sale en la interfaz. «Probar conexión» ya lo evita desde `d15fc0f`; `/status` debe seguir el mismo criterio: un mensaje clasificado en castellano (sin conexión, clave rechazada, modelo inexistente, otro error) y el texto completo solo en el log.

**Origen:** retro, hallazgo 2 (alta). Historia 23 de `easy-setup`.

**Blocked by:** —

**Status:** ready-for-agent

- [ ] `/status` muestra un mensaje clasificado, nunca el cuerpo de la respuesta del Proveedor.
- [ ] El error completo se registra en el log.
- [ ] Test HTTP: un Proveedor falso que repite la clave en el cuerpo del error → la clave no aparece en `/status` (ni en la página completa ni en el parcial).
- [ ] `PRODUCT.md` actualizado (estado: último error del Proveedor).
