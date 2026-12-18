# 06: Búsqueda web en vivo

**What to build:** Desde cualquier página, el lector pulsa `/` o `Ctrl+K`, escribe y ve resultados en vivo (Tipo, breadcrumb, snippet resaltado), puede filtrar por Fuente/Tipo/spec y, al pulsar un resultado, se abre el Documento con scroll a la sección del Fragmento. Las búsquedas tienen URL propia.

**Blocked by:** 03, 05

**Status:** ready-for-agent

- [x] Barra de búsqueda global con atajos `/` y `Ctrl+K`.
- [x] Resultados en vivo vía htmx con debounce (~250 ms).
- [x] Resultados muestran badge de Tipo, título, breadcrumb y snippet resaltado.
- [x] Filtros por Fuente, Tipo e id de spec.
- [x] Pulsar un resultado abre el Documento en el ancla del Fragmento.
- [x] Ruta de búsqueda deep-linkable (consulta y filtros en la URL); funciona al recargar.
- [x] Mensaje claro cuando no hay resultados.
- [x] Tests HTTP: página completa vs parcial, resultados, filtros, enlaces con ancla.
