# 10: Reindexado en caliente

**What to build:** Con `library serve` en marcha, al crear, editar o borrar un `.md` en una Fuente, el índice se actualiza solo en pocos segundos, sin reiniciar.

**Blocked by:** 04, 05

**Status:** ready-for-agent

- [ ] Watcher (fsnotify) recursivo sobre las Fuentes, respetando include/exclude, también en carpetas nuevas.
- [ ] Debounce para agrupar ráfagas de cambios en un único indexado incremental.
- [ ] Solo activo en `serve` (fachada `Watch(ctx)`), se detiene limpiamente al cancelar.
- [ ] Tests de integración sobre la fachada: crear/modificar/borrar archivos y esperar a que la búsqueda refleje el cambio.
