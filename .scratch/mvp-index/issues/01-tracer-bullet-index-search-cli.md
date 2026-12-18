# 01: Tracer bullet — indexar y buscar por CLI

**What to build:** Un desarrollador escribe un `library.yaml` con una Fuente, ejecuta `library index` y luego `library search "consulta"` y obtiene en la terminal los Documentos que contienen el texto. Es el primer camino completo: configuración → recorrido de la Fuente → índice SQLite (FTS5) → búsqueda, todo a través de la fachada `library` (`Open`, `Index`, `Search`, `Close`). En este ticket cada Documento es un único Fragmento; clasificación, fragmentación por encabezados e incremental llegan después.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

- [ ] Módulo Go inicializado; compila sin cgo (SQLite pure-Go) en Windows/macOS/Linux.
- [ ] CLI con subcomandos `index` y `search`, y flag para la ruta de configuración.
- [ ] La configuración aplica defaults (dirección del servidor, ruta del índice, include `**/*.md`, exclusiones típicas: `.git`, `node_modules`, `bin`, `obj`).
- [ ] Configuración inválida falla al abrir con mensaje claro: Fuente sin ruta, ruta inexistente, nombres de Fuente duplicados.
- [ ] Solo se indexan `.md` que encajan con include y no con exclude.
- [ ] Búsqueda de texto completo insensible a mayúsculas y tildes ("configuracion" encuentra "configuración").
- [ ] `library search` imprime Fuente, ruta relativa y puntuación de cada resultado.
- [ ] Tests de integración (TDD) sobre la fachada `library` con fixtures temporales e índice SQLite temporal.
- [ ] Fixtures ficticios en `testdata/` con estructura speckit típica (constitución, `specs/<id>-<slug>/`, skills, docs), sin referencias a proyectos reales.
