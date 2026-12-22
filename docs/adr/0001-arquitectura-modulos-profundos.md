# ADR 0001: Arquitectura en módulos profundos, SQL embebido y política de tests

Estado: aceptado. Completado y corregido por el [ADR 0002](0002-orquestacion-en-indexer-y-retrieval.md): orquestación en `indexer` y `retrieval`, `embed` renombrado a `embedding`, `cmd/` puede importar `internal/web`. La fachada se mueve a `internal/library` en el [ADR 0003](0003-aplicacion-no-libreria.md). Desde #43, lo común de los Proveedores (incluido su HTTP) está en `internal/provider`, que puede usar `internal/config`; `embedding` e `indexer` pueden usar `provider` (§2). Desde #44, el Bibliotecario añade `generation` (Proveedores de generación, sobre `provider`) y `librarian` (orquestación) ([ADR 0006](0006-bibliotecario-modelo-datos-y-citas.md)).

## Contexto

El primer tramo (ticket 01) dejó en un solo archivo el recorrido de disco, el esquema, el SQL y la búsqueda. Es un módulo poco profundo: todo se filtra hacia fuera, el SQL vive como strings dentro del código y la revisión detectó fallos de integridad en el índice (filas huérfanas, sin transacción) que nacen de esa mezcla. Antes de seguir hay que fijar la estructura.

## Decisión

### 1. Módulos profundos con una fachada

- La **fachada** (paquete raíz `library`) es la única interfaz que usan la CLI y la web.
- Detrás hay paquetes en `internal/`, cada uno con una responsabilidad y una interfaz pequeña: `model`, `config`, `source`, `classify`, `mdparse`, `store`, `embed`, `search`, `indexer`, `web` (ver `docs/PLAN.md`), `tree` (árbol de navegación) y `render` (Markdown a HTML).

### 2. Reglas de dependencia

- Todo puede depender de `internal/model`; `model` no depende de ningún otro paquete del proyecto.
- `source` y la fachada pueden usar los tipos de `internal/config` (`SourceConfig`), y `provider` lee con él las Credenciales; `config` no depende de nadie más.
- `embedding` e `indexer` pueden usar `provider`.
- `classify`, `mdparse`, `search`, `tree` y `render` son **puros**: sin disco, sin base de datos, sin red. `render` usa `mdparse` (generador de anclas, frontmatter) para que los ids del HTML coincidan con las anclas de los Fragmentos.
- Solo `store` conoce SQLite; solo `provider` conoce HTTP de proveedores; solo `source` recorre el sistema de archivos; solo `folderpicker` lanza diálogos del sistema (selector de carpetas).
- Las interfaces se definen donde se consumen (p. ej. `indexer` declara el `Store` y el `Embedder` que necesita), no donde se implementan.
- `indexer` y `web` no importan tipos concretos de `store`; reciben interfaces por constructor.
- Prohibidos los ciclos; `cmd/` y la web solo importan la fachada (que reexporta lo que necesitan: tipos, `DocRoute`…). La web define la interfaz `Library` que consume y se construye con ella.

### 3. Acceso a SQL

- `store` es el único paquete con SQL. Su interfaz habla en términos de dominio (`ReplaceDocument`, `RemoveMissing`, `TextCandidates`, `Vectors`, `Tree`…), nunca devuelve filas ni `*sql.DB`.
- Migraciones y consultas viven en archivos `.sql` embebidos con `go:embed` (`store/migrations/NNNN_*.sql`, `store/queries/*.sql`). Migraciones numeradas, aplicadas en orden y registradas en `PRAGMA user_version`.
- Los métodos Go de `store` y el mapeo de filas se escriben a mano.
- Cada escritura es una transacción atómica que mantiene sincronizados documentos, Fragmentos, FTS, vectores y enlaces.
- BM25 se ejecuta en `store` (es SQL de FTS5); la fusión RRF y el agrupado viven en `search` (puro).

### 4. Política de tests

- Seams acordados: la **fachada** y **HTTP** (`httptest`). Todo comportamiento se prueba ahí.
- Excepción: `mdparse`, `classify` y `search` admiten tests de tabla directos, porque tienen muchos casos y son puros. `folderpicker` también, con un ejecutor de comandos falso: comprueba qué comando se lanza en cada sistema y cómo se lee su salida. `tree` y `render` también son puros pero se prueban por la fachada (`Tree`, `Doc`), que ya los ejercita de punta a punta.
- Los internos con E/S (`store`, `source`, `indexer`, `embed`) no se prueban directamente; el adaptador HTTP de `embed` se prueba contra `httptest.Server`.
- Costura interna única: la interfaz `Embedder` (`internal/embed`, reexportada por la fachada), con un embedder falso determinista en los tests; se inyecta con `library.WithEmbedder`. Al ser asíncrono el cálculo de embeddings, los tests esperan con `WaitEmbeddings` y comprueban `Status`.

## Alternativas descartadas

- **sqlc**: no soporta bien tablas virtuales FTS5 ni `bm25()`; las consultas más importantes irían a mano igualmente, y añade herramienta y código generado. Se puede reconsiderar para tablas normales sin cambiar la interfaz de `store`.
- **ORM o query builder (gorm, squirrel)**: pelean con FTS5 y con los vectores, y ocultan el SQL que aquí importa.
- **Paquete único plano**: lo que hay hoy; no escala y mezcla responsabilidades.

## Consecuencias

- Un ticket de prefactor (00) reorganiza el código existente con los tests actuales como red de seguridad.
- Los tickets 02–11 construyen sobre esta estructura.
