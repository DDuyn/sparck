# Library

Biblioteca local de documentación Markdown con búsqueda híbrida (texto + semántica). Go + SQLite + htmx. Ver `docs/PLAN.md` y, para la arquitectura y los patrones, `docs/ARCHITECTURE.md`.

## Forma de trabajo

- **TDD obligatorio** (skill `tdd`): red → green → refactor. Ningún código de producción sin un test que falle primero.
- Flujo: `docs/PLAN.md` → `/to-spec` → `/to-tickets` (en `.scratch/<feature>/issues/`) → `/implement` ticket a ticket con `/tdd` → `/code-review`.
- Tests con `go test ./...`; fixtures markdown en `tests/testdata/`. Tests solo en las costuras acordadas: la fachada `library` y HTTP (`httptest`). Excepción: tests de tabla directos en los paquetes puros `mdparse`, `classify` y `search`.
- Organización de tests: los tests de la fachada (y, más adelante, los HTTP) viven en la carpeta `tests/`, no sueltos en la raíz; los tests de tabla de los paquetes puros van junto a su paquete (`internal/mdparse/`…). Un archivo `<funcionalidad>_test.go` por área (`config`, `index`, `search`, `classify`, `chunks`…), nunca un único archivo grande. Los helpers compartidos viven en `testhelpers_test.go`. Un ticket nuevo añade su propio archivo.
- Arquitectura (módulos profundos, SQL solo en `internal/store` con `.sql` embebido, reglas de dependencia): ver `docs/adr/0001-arquitectura-modulos-profundos.md` `docs/adr/0002-orquestacion-en-indexer-y-retrieval.md` (la fachada solo compone y delega; la orquestación vive en `internal/indexer` y `internal/retrieval`) y `docs/adr/0003-aplicacion-no-libreria.md` (es una aplicación: la fachada vive en `internal/library` y el módulo no exporta paquetes).
- Idioma: el código va en inglés (identificadores, errores, nombres y mensajes de tests); los comentarios de documentación pueden ir en castellano; la UI, la salida de la CLI y los documentos para personas, en castellano. Vocabulario del dominio y su traducción en `GLOSSARY.md`.

## Agent skills

### Issue tracker

Issues y specs viven como markdown local en `.scratch/<feature>/`. See `docs/agents/issue-tracker.md`.

### Triage labels

Etiquetas por defecto (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`) como línea `Status:` en cada ticket. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: `GLOSSARY.md` + `docs/adr/` en la raíz. See `docs/agents/domain.md`.
