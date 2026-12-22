# ADR 0002: La orquestación sale de la fachada; código en inglés

Estado: aceptado. Completa y corrige el [ADR 0001](0001-arquitectura-modulos-profundos.md). La fachada se mueve del paquete raíz a `internal/library` en el [ADR 0003](0003-aplicacion-no-libreria.md).

## Contexto

La auditoría de arquitectura del MVP (tickets 00–11) encontró fricción en la fachada:

- `Library.Index` hacía todo el recorrido (source → classify → mdparse → render → store), que `docs/PLAN.md` asignaba a `indexer`. El paquete `indexer` solo tenía la cola de embeddings: borrarlo apenas quitaba complejidad, porque la orquestación vivía en la fachada.
- La búsqueda híbrida (texto + vectores + RRF) también vivía en la fachada.
- «Embeddings pendientes» estaba repartido entre la cola, `store` y la fachada. `WaitEmbeddings` consultaba el índice cada 10 ms y `Kick` borraba el error anterior.
- `Watch` descartaba el resultado de cada reindexado, y dos `Index` simultáneos fallaban con `SQLITE_BUSY`.
- El indexado dependía de `render` (un paquete de presentación) para extraer enlaces.
- `internal/embed` se llamaba igual que el paquete `embed` de la librería estándar, que `store` y `web` también importan.

## Decisión

### 1. La fachada es la raíz de composición

El paquete raíz `library` valida la configuración, construye los módulos internos y los conecta. Reexporta los tipos que necesitan la CLI y la web. Sus métodos delegan; no orquestan. Para las lecturas sencillas (`Tree`, `Doc`, `Specs`, `Overview`, contadores) puede usar `*store.Store` directamente, porque es ella quien lo crea.

### 2. Orquestación en módulos propios

- **`internal/indexer`**:
  - `Indexer.Run` sincroniza el índice con el disco: source → classify → mdparse → store, en una transacción. Las ejecuciones se **serializan** con un mutex, así que la CLI y `Watch` pueden indexar a la vez sin pisarse. Cada ejecución terminada queda registrada (`Last`), y la fachada la expone en `Status().LastIndex`.
  - `EmbedQueue` es la cola de embeddings. `Wait` espera a una ronda que empiece después de la llamada, sin sondeo. `Progress` reúne el modelo, los embebidos, los pendientes y el error de la última ronda. `Kick` ya no borra el error: el error es el de la última ronda terminada.
- **`internal/retrieval`**: `Searcher.Search` hace la búsqueda híbrida. Pide los Fragmentos por texto y por vectores a `store`, embebe la consulta con un tiempo máximo y fusiona con el paquete puro `search`.
- **`internal/mdparse`** extrae también los enlaces (`Meta.Links`, `ResolveLink`). `render` los usa para reescribir enlaces, pero el camino de escritura ya no depende de `render`.

- **`internal/librarian`** (#44): `Librarian.Ask` recupera los Fragmentos por `retrieval`, pregunta al modelo con `generation` y verifica las Citas con `render.Answer`. `retrieval` ofrece para ello `Searcher.Passages`. Ver [ADR 0006](0006-bibliotecario-modelo-datos-y-citas.md).

### 3. Interfaces donde se consumen

`indexer` declara `DocumentStore`, `Batch`, `EmbeddingStore` y `Embedder`. `retrieval` declara `Store` y `Embedder`. Ninguno importa `store` ni `embedding`. Como Go no tiene tipos de retorno covariantes, la fachada adapta `store.Begin` (que devuelve `*store.Batch`) a `indexer.Batch` con un adaptador de una línea (`indexStore`).

### 4. Reglas de dependencia (sustituye la lista del ADR 0001 §2 donde choque)

- `indexer` puede usar los tipos de `config` (`SourceConfig`) y los paquetes puros (`classify`, `mdparse`), además de `source`.
- `retrieval` puede usar el paquete puro `search`.
- `cmd/library` importa la fachada **y** `internal/web`, porque tiene que montar el servidor. La web solo importa la fachada.
- `internal/embed` pasa a llamarse `internal/embedding`, para no tapar el `embed` de la librería estándar.

### 5. Idioma del código

Todo el código está en inglés: identificadores, mensajes de error, nombres de tests y mensajes de fallo de los tests. Los comentarios de documentación pueden ir en castellano. El texto que ve el usuario (plantillas de la web, salida de la CLI) y los documentos para personas (`README.md`, `GLOSSARY.md`, `PRODUCT.md`, ADRs) siguen en castellano. El contenido de los fixtures va en castellano porque es el dato de dominio que se prueba.

## Consecuencias

- La política de tests del ADR 0001 §4 no cambia. Los seams siguen siendo la fachada y HTTP. `indexer` y `retrieval` no tienen tests propios: se ejercitan de punta a punta por la fachada.
- `Status` gana `LastIndex` (cuándo terminó el último indexado, su informe y su error), también para los que lanza `Watch`.
- `WaitEmbeddings` siempre espera una ronda completa, aunque no haya pendientes. Esa ronda es barata: descarta los vectores de otros modelos y hace una consulta.
