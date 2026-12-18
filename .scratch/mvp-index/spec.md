# Spec: MVP — Indexado, navegación y búsqueda híbrida

Status: ready-for-agent

Origen: `docs/PLAN.md` (Iteración 1). Stack y decisiones de base en ese documento.

## Problem Statement

En proyectos de software que trabajan con flujos spec-driven (p.ej. speckit) y agentes se acumulan cientos de documentos Markdown, a menudo más de mil: specs (`specs/<id>-<slug>/spec.md`, `plan.md`, `tasks.md`…), la constitución, skills con sus referencias, docs de arquitectura, auditorías… Leerlos desde el editor es incómodo: no hay una vista unificada, no se distingue qué es una spec, una skill o la constitución, y encontrar "qué documentos hablan de facturación" o "si la constitución tiene alguna regla sobre X" obliga a buscar texto exacto archivo a archivo. Si la palabra no coincide literalmente, no se encuentra nada.

## Solution

Una aplicación web local, distribuida como un único binario Go (`library serve` → `http://localhost:7777`), que cada persona ejecuta en su máquina. Se configura con un `library.yaml` que declara una o varias **Fuentes** (carpetas raíz con reglas de inclusión/exclusión) y reglas de **Clasificación** por ruta. La app:

- Recorre las Fuentes, clasifica cada **Documento** por **Tipo** (constitución, spec, plan, tasks, artefacto de spec, skill, doc…), lo divide en **Fragmentos** por encabezados y lo guarda en un índice SQLite local.
- Reindexa de forma incremental (por hash) y en caliente cuando cambian archivos.
- Ofrece un lector cómodo: árbol de navegación, renderizado Markdown de calidad (tablas, mermaid, código resaltado), índice de contenidos, backlinks y un índice de specs por id.
- Ofrece búsqueda híbrida en vivo: texto completo (BM25) siempre, y semántica (embeddings) si se configura un proveedor (Ollama local u OpenAI-compatible). Resultados agrupados por documento con snippet y salto a la sección exacta.

La semántica es opcional y no bloquea nada: sin proveedor, la búsqueda funciona solo por texto; con proveedor, los embeddings se calculan en segundo plano.

## User Stories

### Configuración y arranque
1. Como desarrollador, quiero instalar la herramienta con `go install` o descargando un binario, para no depender de runtimes ni servicios externos.
2. Como desarrollador, quiero ejecutar `library serve` y abrir `http://localhost:7777`, para empezar a leer la documentación en segundos.
3. Como desarrollador, quiero declarar en `library.yaml` una o varias Fuentes con nombre y ruta, para reunir la documentación de varios repos en una sola biblioteca.
4. Como desarrollador, quiero definir patrones `include`/`exclude` por Fuente, para ignorar ruido como `node_modules`, `bin`, `obj` o `playwright-report`.
5. Como desarrollador, quiero que la configuración tenga valores por defecto sensatos (dirección, ruta del índice, include `**/*.md`, exclusiones típicas), para escribir el mínimo de YAML.
6. Como desarrollador, quiero que una configuración inválida (Fuente sin ruta, ruta inexistente, proveedor desconocido, nombres de Fuente duplicados) falle al arrancar con un mensaje claro, para corregirla sin adivinar.
7. Como desarrollador, quiero que las claves de API se lean de una variable de entorno indicada en la configuración, para no guardar secretos en el YAML.
8. Como desarrollador, quiero indicar la ruta de la configuración con un flag, para mantener varias bibliotecas distintas.

### Indexado
9. Como desarrollador, quiero ejecutar `library index` para indexar sin levantar el servidor, para preparar o verificar el índice desde la terminal.
10. Como desarrollador, quiero que se indexen solo los `.md` de cada Fuente respetando include/exclude, para que el índice contenga solo documentación relevante.
11. Como desarrollador, quiero que indexar ~1.000 documentos sin embeddings tarde menos de 10 segundos, para no esperar al arrancar.
12. Como desarrollador, quiero que reindexar sin cambios tarde menos de 1 segundo, gracias a la comparación por hash, para poder reindexar a menudo.
13. Como desarrollador, quiero que los documentos modificados se reindexen y los borrados desaparezcan del índice, para que el índice refleje siempre el disco.
14. Como desarrollador, quiero que mientras `serve` está activo los cambios en disco se detecten y reindexen automáticamente (con debounce), para no reiniciar nada al editar una spec.
15. Como desarrollador, quiero que un archivo ilegible o mal formado se registre como aviso y no detenga el indexado, para que un documento roto no tumbe la biblioteca.
16. Como desarrollador, quiero ver el estado del indexado (nº de documentos, Fragmentos, embeddings pendientes) en la UI, para saber si la búsqueda semántica está completa.

### Clasificación y metadatos
17. Como desarrollador, quiero que cada Documento reciba un Tipo según reglas glob ordenadas sobre su ruta relativa (primera que encaje gana), para distinguir constitución, specs, planes, tareas, skills y docs.
18. Como desarrollador, quiero poder redefinir las reglas de Clasificación en la configuración, para adaptarlas a otros proyectos que no usen speckit.
19. Como desarrollador, quiero que de las carpetas `specs/<id>-<slug>/` se extraiga el id de spec y su slug, para filtrar y agrupar todos los artefactos de una misma spec.
20. Como desarrollador, quiero que el título del Documento sea el frontmatter `title`, si no el primer H1, y si no el nombre del archivo, para ver nombres legibles.
21. Como desarrollador, quiero que el frontmatter YAML se lea y se guarde, para mostrarlo y usarlo más adelante en filtros.
22. Como desarrollador, quiero que se registren los enlaces relativos entre `.md`, para ver backlinks en cada documento.

### Fragmentación
23. Como desarrollador, quiero que cada Documento se divida en Fragmentos por encabezados H1–H3, para que la búsqueda apunte a la sección exacta.
24. Como desarrollador, quiero que cada Fragmento conserve su ruta de encabezados (breadcrumb, p.ej. "Constitución › Principios › III") y su ancla, para mostrar contexto y saltar a él.
25. Como desarrollador, quiero que las secciones muy largas (> ~800 tokens) se partan por párrafos con un pequeño solape, para que los embeddings sigan siendo precisos.
26. Como desarrollador, quiero que el texto previo al primer encabezado forme su propio Fragmento, para no perder introducciones.
27. Como desarrollador, quiero que los bloques de código no se partan por encabezados falsos (líneas `#` dentro de código), para que la estructura sea fiel.

### Búsqueda
28. Como desarrollador, quiero buscar con texto completo insensible a mayúsculas y tildes ("configuracion" encuentra "configuración"), para no fallar por acentos.
29. Como desarrollador, quiero que, con un proveedor de embeddings configurado, la búsqueda combine texto y semántica (fusión RRF), para encontrar documentos aunque no compartan palabras exactas con la consulta.
30. Como desarrollador, quiero que sin proveedor (`none`) o con el proveedor caído la búsqueda siga funcionando por texto, para no depender de un servicio externo.
31. Como desarrollador, quiero que los resultados se agrupen por Documento mostrando el mejor Fragmento, su breadcrumb, Tipo y un snippet con los términos resaltados, para decidir rápido qué abrir.
32. Como desarrollador, quiero filtrar resultados por Fuente, Tipo e id de spec, para acotar la búsqueda.
33. Como desarrollador, quiero ejecutar `library search "<consulta>"` desde la terminal, para buscar sin abrir el navegador.
34. Como desarrollador, quiero que si cambio el modelo de embeddings se invaliden y recalculen los vectores, para no mezclar vectores incompatibles.
35. Como desarrollador, quiero que los embeddings se calculen en lotes y en segundo plano, para que el arranque y la búsqueda por texto no esperen.
36. Como desarrollador, quiero que solo se recalculen embeddings de Fragmentos nuevos o modificados, para no gastar tiempo ni dinero en el proveedor.

### Lectura y navegación (UI)
37. Como lector, quiero una página de inicio con las Fuentes, contadores por Tipo y documentos modificados recientemente, para orientarme.
38. Como lector, quiero un árbol lateral por Fuente → Tipo → carpeta, para explorar la documentación sin buscar.
39. Como lector, quiero ver un Documento renderizado con tablas, listas de tareas, código resaltado y diagramas mermaid, para leerlo cómodamente.
40. Como lector, quiero un índice de contenidos (TOC) del Documento en un panel lateral, para saltar entre secciones.
41. Como lector, quiero ver los backlinks (qué documentos enlazan a este), para descubrir documentos relacionados.
42. Como lector, quiero que los enlaces relativos entre `.md` dentro de un documento naveguen dentro de la app, para no salir al editor.
43. Como lector, quiero ver el Tipo, la Fuente, la ruta y el frontmatter del Documento, para entender qué estoy leyendo.
44. Como lector, quiero una página de specs listadas por id con sus artefactos (spec, plan, tasks…), para recorrer el trabajo del proyecto por PBI.
45. Como lector, quiero una barra de búsqueda global accesible con `/` o `Ctrl+K` y resultados en vivo mientras escribo, para buscar sin cambiar de página.
46. Como lector, quiero que al pulsar un resultado se abra el Documento y haga scroll a la sección del Fragmento, para ir directo a lo relevante.
47. Como lector, quiero que todas las vistas tengan URL propia (búsquedas, documentos, secciones) y funcionen al recargar o al compartir el enlace, para usar el historial y marcadores.
48. Como lector, quiero modo claro y oscuro, para leer a gusto.
49. Como lector, quiero que la UI funcione sin JavaScript pesado ni build de Node, para que sea rápida y el binario sea autocontenido.
50. Como lector, quiero un mensaje claro cuando un documento ya no existe o una búsqueda no tiene resultados, para no quedarme ante una página vacía.

### Uso compartido
51. Como miembro del equipo, quiero clonar el repo, copiar un `library.yaml` de ejemplo y arrancar, para usar la misma biblioteca que mis compañeros en mi propia máquina.
52. Como miembro del equipo, quiero un README con instalación, configuración y proveedores soportados, para arrancar sin ayuda.
53. Como desarrollador de esta herramienta, quiero que el propio repo sea una Fuente (sus specs, tickets y ADRs se indexan), para usar la biblioteca con su propia documentación.

## Implementation Decisions

- **Binario único en Go**, compilable sin cgo en Windows, macOS y Linux. CLI con subcomandos `serve`, `index`, `search` y flag de ruta de configuración.
- **Fachada `library`** como interfaz pública profunda que usan CLI y web:
  - `Open(cfg) → Library` (abre/migra el índice).
  - `Index(ctx) → IndexReport` (añadidos, modificados, borrados, sin cambios, avisos).
  - `Search(ctx, query, filters) → []Result` (agrupado por Documento, con mejor Fragmento, breadcrumb, ancla, snippet resaltado, Tipo, Fuente, puntuación).
  - `Doc(source, relPath) → Document` (metadatos, HTML renderizado, TOC, backlinks).
  - `Tree()`, `Specs()`, `Status()` y `Watch(ctx)`.
  - `Close()`.
  Los módulos internos (config, source, classify, mdparse, store, embed, search, indexer, web) quedan ocultos detrás de ella.
- **Interfaz `Embedder`** (`Embed(ctx, texts) → [][]float32`, `Model()`): única costura interna. Adaptadores `ollama`, `openai` (cualquier API compatible: OpenAI, Azure OpenAI, LM Studio, GitHub Models) y `none`.
- **Almacenamiento**: SQLite pure-Go con FTS5 (tokenizer `unicode61 remove_diacritics 2`). Esquema:
  - `documents(id, source, rel_path, type, title, spec_id, frontmatter_json, hash, mtime, indexed_at)`
  - `chunks(id, doc_id, ord, heading_path, anchor, content, token_estimate)`
  - `chunks_fts` (FTS5 externo sobre `heading_path`, `content`)
  - `embeddings(chunk_id, model, dim, vector BLOB float32)`
  - `links(from_doc, to_path)` (se guarda la ruta de destino, no su id, para que un enlace a un documento aún no indexado cuente cuando aparezca)
  Migraciones versionadas al abrir.
- **Indexado incremental** por hash del contenido; documentos sin cambios no se reparsean ni re-embeben. Borrados en disco eliminan documento, Fragmentos, vectores y enlaces.
- **Clasificación**: lista ordenada de reglas glob sobre la ruta relativa; la primera que encaja gana. Defaults orientados a speckit (constitución, spec, plan, tasks, artefacto de spec, skill, doc). El id de spec se extrae de `specs/<id>-<slug>/`.
- **Fragmentación** por H1–H3 con breadcrumb y ancla compatibles con los ids que genera el renderizador; división por párrafos con solape si supera ~800 tokens. Texto a embeber: `título › breadcrumb` + contenido.
- **Búsqueda**: FTS5 `bm25()` top 50 + coseno por fuerza bruta en Go sobre vectores del modelo activo top 50, fusionados con RRF (k=60); agrupado por Documento. Si el embedder falla o no hay vectores, degrada a solo FTS sin error.
- **Cola de embeddings** asíncrona en lotes (`batch_size`), sin bloquear `Index` ni `Search`; vectores de un modelo distinto al configurado se invalidan.
- **Watcher** con fsnotify y debounce, que dispara indexado incremental sólo en `serve`.
- **Web**: `html/template` + htmx, assets embebidos. Layout de 3 zonas (árbol, contenido, TOC); los backlinks van al final del contenido. Cada handler devuelve página completa o parcial según la cabecera `HX-Request`; navegación con `hx-push-url` para URLs deep-linkables. Rutas: `/`, `/doc/{source}/{path}`, `/search?q=&source=&type=&spec=`, `/specs`, `/status` (parcial con polling). CSS propio con variables y modo claro/oscuro; mermaid y resaltado en cliente.
- **Renderizado Markdown** con goldmark (GFM, frontmatter, ids automáticos en encabezados); enlaces relativos entre `.md` reescritos a rutas `/doc/...`.
- **Configuración** YAML con defaults y validación al arrancar; secretos solo vía variable de entorno.

## Testing Decisions

- **TDD obligatorio** (red → green → refactor) por ticket.
- **Buenos tests**: verifican comportamiento observable a través de interfaces públicas, no detalles internos (ni SQL, ni estructuras privadas, ni HTML exacto más allá de lo significativo). Deben sobrevivir a refactors internos.
- **Costura 1 — fachada `library`**: tests de integración que crean una carpeta temporal con fixtures Markdown (copias de `tests/testdata/`), un índice SQLite temporal, llaman a `Open/Index/Search/Doc/Tree/Specs/Status` y comprueban resultados. Cubren: include/exclude, clasificación, id de spec, títulos, Fragmentos y breadcrumbs, incremental (modificar/borrar/sin cambios), insensibilidad a tildes, filtros, backlinks, degradación sin embeddings, invalidación al cambiar modelo, watcher.
- **Costura 2 — HTTP**: tests con `httptest` sobre el servidor completo construido con una `Library` real sobre fixtures. Comprueban códigos de estado, página completa vs parcial según `HX-Request`, presencia de resultados/anclas/TOC/backlinks, 404 en documentos inexistentes.
- **Embedder falso determinista** inyectado por la interfaz `Embedder` (vectores derivados de palabras clave/sinónimos definidos en el test) para probar la búsqueda semántica y la fusión sin red. Los adaptadores `ollama`/`openai` se prueban contra un `httptest.Server` que simula la API.
- **Configuración**: tests de carga/validación a través de `Open` o del cargador público con YAML en memoria.
- **Prior art**: no hay código previo en el repo; estos tests fijan el patrón. Fixtures en `tests/testdata/` con contenido ficticio que imita una estructura speckit típica (constitución, `specs/<id>-<slug>/`, skills, docs).
- **Rendimiento** (< 10 s / < 1 s) se verifica manualmente contra un repositorio real con ~1.000 `.md`, no en la suite.

## Out of Scope

- Bibliotecaria / chat RAG (Iteración 2).
- Formatos distintos de `.md` (código fuente, PDF, Word…).
- Servidor compartido multiusuario, autenticación, despliegue.
- Edición de documentos desde la UI.
- Base de datos vectorial externa o índices ANN.
- Filtros por campos arbitrarios del frontmatter (se guarda, pero no se filtra aún).
- SPA / build de frontend con Node.

## Further Notes

- Vocabulario de dominio a consolidar en `GLOSSARY.md`: **Fuente**, **Documento**, **Tipo**, **Clasificación**, **Fragmento**, **Breadcrumb**, **Embedding**, **Proveedor**.
- Criterios de aceptación manuales contra un repositorio real: buscar un término de negocio devuelve las specs relevantes con salto a sección; con Ollama, una consulta parafraseada (sin palabras en común) encuentra la spec correspondiente.
- La herramienta es agnóstica del proyecto: ni el código, ni los defaults, ni la documentación deben referirse a proyectos concretos.
- Incluir un `library.yaml` de ejemplo cuya primera Fuente sea el propio repo, clasificando `.scratch/**/issues/**` como `ticket` y `docs/adr/**` como `adr`.
