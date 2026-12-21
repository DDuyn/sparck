# 03: Un solo dueño de «aplicar una configuración»

**What to build:** El cambio en caliente está repartido entre `indexer.Reconfigure` (con un callback `applied`), `indexer.Embeddings`, `retrieval.SetEmbedder` y estado de la fachada. La fachada decide si cambió el Proveedor (`credGen`/`appliedGen`, `internal/library/library.go:127-133` y `:358-377`) y reapunta los vigilantes (`internal/library/watch.go:61-130`). Según los ADR 0002 §1 y 0005, la fachada solo valida, construye el Proveedor y delega. Hay que llevar esa orquestación a un módulo profundo (en `internal/indexer` o donde decida el diseño) y dejar la fachada como composición.

**Origen:** retro, hallazgo 3 (media). Commits `854ffba`, `2070753`, `b46e9b0`, `8b3769a`.

**Blocked by:** 01

**Status:** needs-triage

- [ ] Decidir el módulo dueño (con `ariadna:codebase-design`); si contradice un ADR, registrar el cambio.
- [ ] La fachada no guarda estado para decidir si cambió el Proveedor ni reapunta vigilantes.
- [ ] Los tests de `Reconfigure` y `Watch` existentes siguen en verde sin cambiar su comportamiento (refactor).
