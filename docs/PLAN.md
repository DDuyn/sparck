# Sparck — Plan de implementación

> El producto se llamaba `library` cuando se escribió este plan; el nombre cambió a Sparck en el ADR 0004.

Biblioteca local de documentación Markdown de proyectos (speckit specs, skills, constitución, docs).
Navegación cómoda + búsqueda híbrida (texto + semántica). Iteración 2: "bibliotecaria" (RAG con LLM).

## Decisiones cerradas

- **Lenguaje**: Go, un único binario (`sparck serve` → `http://localhost:7777`).
- **Ejecución**: local por usuario (clonar repo / `go install`). Sin auth.
- **Alcance**: solo `.md`.
- **Storage**: SQLite con `modernc.org/sqlite` (pure Go, sin cgo) + FTS5. Fichero `./.sparck/index.db`.
- **Vectores**: guardados como BLOB float32 en SQLite; similitud coseno por fuerza bruta en Go (≈10k chunks, ms).
- **Frontend**: Go `html/template` + **htmx**, assets embebidos con `embed`. Sin build de Node.
- **Markdown**: `goldmark` (+ GFM, frontmatter via `goldmark-meta`, ids en headings). Mermaid y resaltado en cliente.
- **Proveedores**: configurables. Adaptadores `ollama` y `openai` (compatible: OpenAI, Azure OpenAI, LM Studio, GitHub Models) + `none`.
- **Semántica en MVP**: sí, pero opcional. Si `embeddings.provider: none` → solo FTS. Embeddings se calculan en segundo plano y no bloquean la búsqueda por texto.

## Configuración (`sparck.yaml`)

```yaml
server:
  addr: 127.0.0.1:7777
index:
  path: .sparck/index.db
sources:
  - name: mi-proyecto
    path: ../mi-proyecto
    include: ["**/*.md"]
    exclude: ["**/node_modules/**", "**/playwright-report/**", "**/bin/**", "**/obj/**", "**/.git/**"]
classify:            # primera regla que encaje gana; glob sobre ruta relativa
  - { pattern: "**/constitution*.md", type: constitution }
  - { pattern: "specs/*/spec.md",     type: spec }
  - { pattern: "specs/*/plan.md",     type: plan }
  - { pattern: "specs/*/tasks.md",    type: tasks }
  - { pattern: "specs/**",            type: spec-artifact }
  - { pattern: "**/skills/**",        type: skill }
  - { pattern: "**/*",                type: doc }
embeddings:
  provider: ollama   # ollama | openai | none
  model: nomic-embed-text
  endpoint: http://localhost:11434
  api_key_env: ""    # p.ej. OPENAI_API_KEY (nunca la key en claro)
  batch_size: 32
chat:                # iteración 2
  provider: none
```

## Estructura

Ver `docs/adr/0001-arquitectura-modulos-profundos.md` (reglas de dependencia, acceso a SQL, política de tests) `docs/adr/0002-orquestacion-en-indexer-y-retrieval.md` (la fachada como raíz de composición, orquestación en `indexer` y `retrieval`, idioma del código) y `docs/adr/0003-aplicacion-no-libreria.md` (la fachada vive en `internal/library`).

```
internal/library/              # fachada y raíz de composición: Open, Index, Search, Doc, Tree, Specs, Overview, Status, Watch
cmd/sparck/main.go             # CLI fina: flags + llamadas a la fachada; monta internal/web
internal/model/                # tipos de dominio puros (Document, Chunk, DocType, Filters); no depende de nadie
internal/config/               # carga + validación yaml, defaults
internal/source/               # walk + include/exclude + hash + watcher (fsnotify, debounce)
internal/classify/             # PURO. reglas glob → tipo; extrae spec id/slug de specs/<id>-<slug>/
internal/mdparse/              # PURO. título, frontmatter, chunks por heading, enlaces (ResolveLink)
internal/store/                # ÚNICO con SQL. migrations/*.sql y queries/*.sql embebidos (go:embed)
internal/embedding/            # interfaz Embedder + ollama, openai, none
internal/search/               # PURO. fusión RRF + agrupado por documento + snippet en tramos
internal/tree/                 # PURO. árbol Fuente → Tipo → carpetas → documento
internal/render/               # PURO. goldmark (GFM) → HTML, TOC, reescritura de enlaces .md; ids = anclas de mdparse
internal/indexer/              # orquesta la escritura: Indexer (source → classify → mdparse → store, serializado) y EmbedQueue
internal/retrieval/            # orquesta la búsqueda híbrida: texto + vectores + fusión con search
internal/web/                  # handlers, templates (layout + parciales), static embebido (htmx, highlight.js, mermaid)
```

## Modelo de datos

- `documents(id, source, rel_path, type, title, spec_id, frontmatter_json, hash, mtime, indexed_at)`
- `chunks(id, doc_id, ord, heading_path, anchor, content, token_estimate)`
- `chunks_fts` (FTS5, content=chunks: heading_path, content; tokenizer `unicode61 remove_diacritics 2`)
- `embeddings(chunk_id, model, dim, vector BLOB)`: un vector por Fragmento y modelo (float32 little-endian). Si cambia `model`, los de otro modelo se descartan y se recalculan. Un trigger los borra con su Fragmento (migración 0005).
- `links(from_doc, to_path)`: enlaces relativos entre .md de una misma Fuente, para backlinks. Se guarda la **ruta** de destino y no su id: un enlace a un .md que todavía no está indexado cuenta en cuanto aparezca, sin depender del orden de indexado (migración 0004, junto con `documents.mtime`: fecha de modificación del archivo, para "recientes").

Chunking: dividir por H1–H3; si un chunk > ~800 tokens, partir por párrafos con solape pequeño. El texto embebido = `título doc › heading path\n\ncontenido`.

## Búsqueda

1. FTS5 `bm25()` top 50.
2. Si hay embeddings: embed de la query, coseno sobre todos los vectores, top 50.
3. Fusión RRF (k=60). Agrupar por documento en la UI mostrando el mejor chunk + snippet resaltado.
4. Filtros: source, type, spec_id. Búsqueda en vivo con htmx (`hx-trigger="input changed delay:250ms"`).

## UX / Frontend

- Layout 3 zonas: sidebar (árbol por source → tipo → carpeta), contenido, panel derecho (TOC). Los backlinks van en un panel al final del contenido, visible también en pantallas estrechas donde el panel derecho se oculta. Además: `/specs` (specs por id con sus artefactos) y un inicio con Fuentes, contadores por Tipo y recientes (fachada: `Specs`, `Overview`).
- Barra de búsqueda global con atajo `/` o `Ctrl+K`; resultados como lista con badges de tipo, breadcrumb y snippet.
- Click en resultado → abre doc y hace scroll al anchor del chunk.
- Páginas: `/` (inicio: fuentes, contadores por tipo, recientes), `/doc/{source}/{path}`, `/search?q=`, `/specs` (índice de specs por id).
- Arquitectura front: templates por `layout` + `partials` (fragmentos que htmx reemplaza); los handlers devuelven parcial si `HX-Request`, página completa si no (URLs navegables y deep-linkables, `hx-push-url`).
- CSS propio ligero (variables, modo claro/oscuro). Sin frameworks pesados.
- Estado de indexación visible (n docs, embeddings pendientes) vía polling htmx.

## Iteraciones

**Iteración 1 (MVP)** — en este orden, con tests en cada paso:
1. Scaffold: `go mod init`, CLI, config + validación.
2. Walk + classify + mdparse (tests con fixtures en `tests/testdata/`).
3. Store SQLite + indexado incremental por hash; comando `library index`.
4. FTS search + comando `library search` (verificar contra AllInOne).
5. Web: layout, árbol, visor de doc, búsqueda htmx.
6. Embeddings (ollama/openai/none) en cola async + búsqueda híbrida RRF.
7. Watcher fsnotify con debounce → reindex incremental.
8. README con instalación y config.

**Iteración 2** — Bibliotecaria: `chat` provider, endpoint `/ask` con streaming (SSE), recupera top-k chunks con la búsqueda híbrida, prompt que obliga a citar `archivo › sección`, citas clicables.

## Criterios de aceptación MVP

- Indexa un repositorio real con ~1000 md en < 10 s sin embeddings.
- Reindex sin cambios < 1 s (hash).
- Buscar un término de negocio devuelve specs relevantes con snippet y salto a sección.
- Con Ollama configurado, una consulta parafraseada encuentra la spec correspondiente aunque no coincidan palabras.
- `go test ./...` verde; `go vet` limpio; compila en Windows sin cgo.

## Búsqueda semántica (ticket 08)

- **Costura**: `embedding.Embedder` (`Model()`, `Embed(ctx, textos)`), reexportada como `library.Embedder`; se inyecta con `library.Open(cfg, library.WithEmbedder(e))`. `provider: none` (por defecto) la desactiva. Los Proveedores reales (Ollama, OpenAI-compatible) son el ticket 09.
- **Cola**: es el propio índice (Fragmentos sin vector del modelo actual). Un trabajador en segundo plano, que arranca con `Open` y se detiene con `Close`, la vacía por lotes (`batch_size`) tras cada `Index`. `Index` y `Search` no esperan; `WaitEmbeddings` espera a una ronda completa (CLI y tests); `Status` expone embebidos, pendientes y el error de la última ronda.
- **Texto embebido**: `título › ruta de encabezados`, línea en blanco, contenido (sin repetir el título si la ruta ya empieza por él).
- **Búsqueda híbrida**: top 50 Fragmentos por FTS + top 50 por coseno (solo similitud > 0), fusionados con RRF (k=60) y agrupados por Documento. Si no hay Proveedor, vectores o el Proveedor falla o tarda más de 3 s, solo texto y sin error. Sin vectores calculados ni siquiera se llama al Proveedor.
- **SQLite**: modo WAL y `busy_timeout` de 10 s en cada conexión; sin ellos, indexar, buscar y escribir embeddings a la vez da `database is locked` (hay un test que lo comprueba, y falla si se quitan). Efectos: junto al índice aparecen `index.db-wal` y `index.db-shm` mientras está abierto (ya cubiertos por el `.gitignore` de `.library/`), y WAL no funciona sobre unidades de red: el índice debe estar en un disco local.
- **Vectores obsoletos**: guardar un vector comprueba que el Fragmento siga existiendo con el mismo contenido y ruta con los que se calculó. Si el Documento se reindexó mientras el Proveedor calculaba (el Fragmento nuevo puede reutilizar el id del viejo), el vector se descarta y el Fragmento sigue pendiente.
- **Cola**: vive en `internal/indexer` (`EmbedQueue`) y declara las interfaces mínimas de índice y Proveedor que necesita. Un Proveedor que entra en pánico no tumba el proceso: es un error de la ronda.
- **Límites conocidos**: un Documento modificado vuelve a embeber todos sus Fragmentos (no se reutilizan vectores por contenido); no hay reintento automático si el Proveedor falla (se reintenta en el siguiente `Index`); solo cuentan los Fragmentos con coseno > 0 y no hay umbral configurable, así que con semántica activa una consulta casi siempre devuelve algo; un Proveedor caído o lento retrasa cada búsqueda hasta 3 s (el tiempo máximo para embeber la consulta; no hay disyuntor); cada búsqueda lee todos los vectores del modelo (suficiente para ~10k Fragmentos).
