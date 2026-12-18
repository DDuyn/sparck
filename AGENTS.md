# Library

Biblioteca local de documentación Markdown con búsqueda híbrida (texto + semántica). Go + SQLite + htmx. Ver `docs/PLAN.md`.

## Forma de trabajo

- **TDD obligatorio** (skill `tdd`): red → green → refactor. Ningún código de producción sin un test que falle primero.
- Flujo: `docs/PLAN.md` → `/to-spec` → `/to-tickets` (en `.scratch/<feature>/issues/`) → `/implement` ticket a ticket con `/tdd` → `/code-review`.
- Tests con `go test ./...`; fixtures markdown en `testdata/`. Tests solo en las costuras acordadas: la fachada `library` y HTTP (`httptest`). Excepción: tests de tabla directos en los paquetes puros `mdparse`, `classify` y `search`.
- Organización de tests: un archivo `<funcionalidad>_test.go` por área (`config`, `index`, `search`, `classify`, `chunks`…), nunca un único archivo grande. Los helpers compartidos viven en `testhelpers_test.go`. Un ticket nuevo añade su propio archivo.
- Arquitectura (módulos profundos, SQL solo en `internal/store` con `.sql` embebido, reglas de dependencia): ver `docs/adr/0001-arquitectura-modulos-profundos.md`.

## Agent skills

### Issue tracker

Issues y specs viven como markdown local en `.scratch/<feature>/`. See `docs/agents/issue-tracker.md`.

### Triage labels

Etiquetas por defecto (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`) como línea `Status:` en cada ticket. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: `GLOSSARY.md` + `docs/adr/` en la raíz. See `docs/agents/domain.md`.
