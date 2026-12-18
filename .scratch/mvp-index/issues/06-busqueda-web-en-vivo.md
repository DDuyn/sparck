# 06: Búsqueda web en vivo

**What to build:** Desde cualquier página, el lector pulsa `/` o `Ctrl+K`, escribe y ve resultados en vivo (Tipo, breadcrumb, snippet resaltado), puede filtrar por Fuente/Tipo/spec y, al pulsar un resultado, se abre el Documento con scroll a la sección del Fragmento. Las búsquedas tienen URL propia.

**Blocked by:** 03, 05

**Status:** ready-for-agent

- [ ] Barra de búsqueda global con atajos `/` y `Ctrl+K`.
- [ ] Resultados en vivo vía htmx con debounce (~250 ms).
- [ ] Resultados muestran badge de Tipo, título, breadcrumb y snippet resaltado.
- [ ] Filtros por Fuente, Tipo e id de spec.
- [ ] Pulsar un resultado abre el Documento en el ancla del Fragmento.
- [ ] Ruta de búsqueda deep-linkable (consulta y filtros en la URL); funciona al recargar.
- [ ] Mensaje claro cuando no hay resultados.
- [ ] Tests HTTP: página completa vs parcial, resultados, filtros, enlaces con ancla.
