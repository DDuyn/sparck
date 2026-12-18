# 04: Indexado incremental

**What to build:** Reindexar es barato y fiel al disco. `Index` solo reprocesa Documentos cuyo contenido cambió (hash), elimina del índice los que se borraron y no se detiene por un archivo ilegible. Devuelve un `IndexReport` (añadidos, modificados, borrados, sin cambios, avisos) que la CLI imprime.

**Blocked by:** 00

**Status:** ready-for-agent

- [x] Documentos sin cambios no se reparsean.
- [x] Documentos modificados se reindexan (Fragmentos sustituidos).
- [x] Documentos borrados desaparecen del índice junto con sus Fragmentos (y, cuando existan, vectores y enlaces).
- [x] Un archivo ilegible o mal formado se reporta como aviso y el resto se indexa.
- [x] `IndexReport` con contadores y avisos; `library index` lo imprime.
- [x] Migraciones de esquema versionadas al abrir el índice.
- [x] Tests de integración sobre la fachada: indexar, modificar, borrar, reindexar sin cambios.
