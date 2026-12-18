# 01: Tracer bullet — indexar y buscar por CLI

**What to build:** Un desarrollador escribe un `library.yaml` con una Fuente, ejecuta `library index` y luego `library search "consulta"` y obtiene en la terminal los Documentos que contienen el texto. Es el primer camino completo: configuración → recorrido de la Fuente → índice SQLite (FTS5) → búsqueda, todo a través de la fachada `library` (`Open`, `Index`, `Search`, `Close`). En este ticket cada Documento es un único Fragmento; clasificación, fragmentación por encabezados e incremental llegan después.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

- [x] Módulo Go inicializado; compila sin cgo (SQLite pure-Go) en Windows/macOS/Linux.
- [x] CLI con subcomandos `index` y `search`, y flag para la ruta de configuración.
- [x] La configuración aplica defaults (dirección del servidor, ruta del índice, include `**/*.md`, exclusiones típicas: `.git`, `node_modules`, `bin`, `obj`).
- [x] Configuración inválida falla al abrir con mensaje claro: Fuente sin ruta, ruta inexistente, nombres de Fuente duplicados.
- [x] Solo se indexan `.md` que encajan con include y no con exclude.
- [x] Búsqueda de texto completo insensible a mayúsculas y tildes ("configuracion" encuentra "configuración").
- [x] `library search` imprime Fuente, ruta relativa y puntuación de cada resultado.
- [x] Tests de integración (TDD) sobre la fachada `library` con fixtures temporales e índice SQLite temporal.
- [x] Fixtures ficticios en `tests/testdata/` con estructura speckit típica (constitución, `specs/<id>-<slug>/`, skills, docs), sin referencias a proyectos reales.
