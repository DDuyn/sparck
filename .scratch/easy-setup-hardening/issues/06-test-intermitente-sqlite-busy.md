# 06: Test intermitente `SQLITE_BUSY` en `Index`

**What to build:** En torno a 1 de cada 20 ejecuciones, `Index` falla con `SQLITE_BUSY` mientras la cola de embeddings escribe. Se vio en el ticket 06 de `easy-setup` y ya ocurría en `0fa49ae`. El DSN lleva `busy_timeout(10000)` y WAL (`internal/store/store.go:59-63`), así que el fallo apunta a otra causa (por ejemplo, una transacción que pasa de lectura a escritura, que en WAL falla con `SQLITE_BUSY` sin esperar). Como `go test -race` corre en el hook `pre-push` y en la CI, un fallo intermitente acaba parando la línea o enseña a reintentar sin mirar.

**Origen:** retro, hallazgo 6 (media).

**Blocked by:** —

**Status:** ready-for-agent

- [ ] Reproducir el fallo de forma fiable (`go test -race -count=N` sobre el test afectado) y anotar qué test es y la causa (con `ariadna:diagnosing-bugs`).
- [ ] Arreglar la causa en `internal/store` o en quien abre la transacción, no subir el timeout.
- [ ] El test afectado pasa en `-count=100` con `-race`.
