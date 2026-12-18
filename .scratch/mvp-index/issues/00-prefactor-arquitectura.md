# 00: Prefactor — estructura de módulos y SQL embebido

**What to build:** Reorganizar el código del ticket 01 según `docs/adr/0001-arquitectura-modulos-profundos.md` sin cambiar el comportamiento visible: `library index` y `library search` se comportan igual, y todos los tests existentes siguen verdes sin modificarse (son la red de seguridad). El resultado es la estructura de paquetes en `internal/` con sus reglas de dependencia, y `store` como único lugar con SQL, en archivos `.sql` embebidos.

**Blocked by:** 01

**Status:** ready-for-agent

- [ ] Paquetes creados según el ADR: `model`, `config`, `source`, `store` (más `classify`, `mdparse`, `search`, `indexer`, `embed` y `web` solo cuando un ticket los necesite; no crear paquetes vacíos).
- [ ] La fachada (paquete raíz) solo orquesta: no contiene SQL ni recorre el disco.
- [ ] `config` contiene carga, defaults y validación; `LoadConfig` y `Open` mantienen su comportamiento público.
- [ ] `source` recorre una Fuente aplicando include/exclude y entrega archivos con ruta relativa, contenido y hash; se documenta (comentario) el truco de exclusión de carpetas.
- [ ] `store` es el único paquete con SQL: migraciones en `migrations/NNNN_*.sql` y consultas en `queries/*.sql`, embebidas con `go:embed`; versión de esquema en `PRAGMA user_version`.
- [ ] Interfaz de `store` en términos de dominio; no expone `*sql.DB` ni filas.
- [ ] Cada escritura de Documento es una transacción atómica, y reindexar el mismo Documento no deja filas huérfanas en FTS (con un test de regresión a través de la fachada).
- [ ] `Search("")` devuelve resultado vacío o error claro, nunca un error de sintaxis de FTS.
- [ ] Valor por defecto para la dirección del servidor en `config` y un `exclude` de una Fuente que se añade a los valores por defecto en lugar de sustituirlos (con tests por la fachada).
- [ ] La CLI valida el subcomando antes de abrir el índice.
- [ ] Las reglas de dependencia del ADR se cumplen (sin ciclos; `model` no importa nada del proyecto).
- [ ] `go vet`, `gofmt` y `go test ./...` limpios; compila con `CGO_ENABLED=0`.
