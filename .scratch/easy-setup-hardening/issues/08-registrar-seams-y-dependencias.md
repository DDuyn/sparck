# 08: Registrar el seam de tests de la CLI y el import de `internal/version`

**What to build:** Dos desviaciones de los ADR que funcionan pero no están registradas:

- `cmd/sparck/main_test.go` y `cmd/sparck/serve_test.go` prueban la CLI a través de un `env` inyectable (`cmd/sparck/main.go:31-45`). `AGENTS.md` y el ADR 0001 §4 solo admiten como seams la fachada y HTTP, con los tests en `tests/`. La excepción solo la justifica el ticket 01 de `easy-setup`.
- `internal/web/web.go:24` y `cmd/sparck/main.go:20` importan `internal/version` directamente (`edcaabf`). Los ADR 0001 §2 y 0002 §4 dicen que la web solo importa la fachada y que `cmd` importa la fachada y `web`.

**Origen:** retro, hallazgos 8 y 9 (baja).

**Blocked by:** —

**Status:** ready-for-human

- [ ] Decidir si se aceptan o se corrigen (por ejemplo, exponer la versión por la fachada).
- [ ] Si se aceptan: recogerlas en `AGENTS.md`, `docs/ARCHITECTURE.md` §3 y un ADR (o una enmienda al 0001).
