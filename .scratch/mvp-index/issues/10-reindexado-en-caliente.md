# 10: Reindexado en caliente

**What to build:** Con `library serve` en marcha, al crear, editar o borrar un `.md` en una Fuente, el índice se actualiza solo en pocos segundos, sin reiniciar.

**Blocked by:** 04, 05

**Status:** done

- [x] Watcher (fsnotify) recursivo sobre las Fuentes, respetando include/exclude, también en carpetas nuevas.
- [x] Debounce para agrupar ráfagas de cambios en un único indexado incremental.
- [x] Solo activo en `serve` (fachada `Watch(ctx)`), se detiene limpiamente al cancelar.
- [x] Tests de integración sobre la fachada: crear/modificar/borrar archivos y esperar a que la búsqueda refleje el cambio.
