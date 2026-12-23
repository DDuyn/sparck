# Arquitectura

Documento técnico de Sparck: cómo está construida, qué patrones usa y por qué, y en qué fuentes se apoya cada decisión. Las decisiones vinculantes están en los ADR ([0001](adr/0001-arquitectura-modulos-profundos.md), [0002](adr/0002-orquestacion-en-indexer-y-retrieval.md), [0003](adr/0003-aplicacion-no-libreria.md), [0004](adr/0004-nombre-sparck.md)); el vocabulario, en el [glosario](../GLOSSARY.md); los contratos de producto, en [PRODUCT.md](../PRODUCT.md). Las referencias numeradas [n] están al final.

## 1. Visión general

Sparck es un **único proceso Go** que cada persona ejecuta en su máquina. No hay servidor central ni servicios auxiliares: el índice es un archivo SQLite local, las conversaciones guardadas otro (`conversations.db`, ADR 0008) y la interfaz es HTML servido por el propio binario. El único sistema externo, opcional, es el **Proveedor de embeddings** (Ollama local o una API compatible con OpenAI). El del Bibliotecario puede ser además GitHub Copilot, un programa que instala la persona y Sparck arranca en cada pregunta (ADR 0007).

```mermaid
flowchart LR
    user([Persona]) -->|navegador| web
    user -->|terminal| cli
    subgraph proc[Proceso sparck]
        cli[CLI<br/>cmd/sparck] --> facade[Fachada<br/>internal/library]
        web[Web htmx<br/>internal/web] --> facade
    end
    facade -->|lee Markdown| fs[(Fuentes<br/>carpetas .md)]
    facade -->|SQL| db[(Índice SQLite<br/>.sparck/index.db)]
    facade -.->|HTTP, opcional| prov[Proveedor de embeddings<br/>Ollama / OpenAI]
```

Tres flujos de trabajo:

1. **Indexado**: recorrer las Fuentes, clasificar y trocear los Documentos y escribirlos en el índice.
2. **Embeddings**: en segundo plano, calcular un vector por Fragmento con el Proveedor.
3. **Consulta**: buscar (texto y, si hay vectores, semántica), navegar y leer.

## 2. Estructura del código

Sparck es una aplicación, no una librería (ADR 0003). Por eso sigue la disposición estándar de Go para un módulo que solo ofrece comandos [1]: `cmd/sparck` es el ejecutable y todo lo demás vive en `internal/`, que ningún otro módulo puede importar (el compilador lo impide) [2]. El módulo no exporta ningún paquete importable.

```
cmd/sparck            CLI: flags → fachada; monta la web
internal/
  library             fachada de la aplicación y raíz de composición
  web                 HTTP + html/template + htmx; solo conoce la fachada
  indexer             orquesta la escritura: Indexer y EmbedQueue
  retrieval           orquesta la búsqueda híbrida
  librarian           orquesta una pregunta: recuperar, preguntar y verificar las Citas
  store               único paquete con SQL (migraciones y consultas .sql embebidas)
  source              único que lee el sistema de archivos (walk + fsnotify)
  provider            lo común de los Proveedores: catálogo, claves, validación, causas, modelos y transporte HTTP
  embedding           adaptadores que calculan vectores
  generation          adaptadores que generan texto (Ollama, compatibles con OpenAI y GitHub Copilot)
  config              sparck.yaml: carga, valores por defecto, validación
  classify   (puro)   Tipo e id de spec a partir de la ruta
  mdparse    (puro)   título, frontmatter, Fragmentos, enlaces
  search     (puro)   RRF, coseno, agrupado por Documento, snippets
  tree       (puro)   árbol, specs y vista general
  render     (puro)   Markdown → HTML, índice de contenidos
  model               tipos de dominio compartidos; no depende de nadie
```

### Dependencias

```mermaid
flowchart TD
    cmd[cmd/sparck] --> lib[internal/library<br/>fachada]
    cmd --> web
    web --> lib
    lib --> indexer & retrieval & store & embedding & provider & config & classify & tree & render
    indexer --> source & classify & mdparse & config & provider
    embedding --> provider
    provider --> config
    retrieval --> search
    lib --> librarian
    librarian --> generation & render & provider
    generation --> provider
    render --> mdparse
    source --> config
```

Reglas (ADR 0001 §2 y ADR 0002 §4):

- **Una sola dirección.** Los paquetes de orquestación (`indexer`, `retrieval`) dependen de los puros y de interfaces; nunca al revés. No hay ciclos (Go no los admite entre paquetes).
- **E/S aislada.** Cada sistema externo tiene un único paquete que lo toca: `store` (SQLite), `source` (disco), `provider` (HTTP con Proveedores). Si cambia SQLite o un Proveedor, el cambio queda en un solo sitio (**localidad**).
- **Lo común de los Proveedores, en `provider`.** No sabe para qué se usa cada uno: quien lo usa le da su sección de la configuración (`Section`) y construye sus adaptadores sobre `provider.Client`. `embedding` pone los que calculan vectores; los que generan texto están en `generation`, sin depender de `embedding`. Copilot no va por HTTP: su transporte es `provider/copilot.go`.
- **Paquetes puros.** `classify`, `mdparse`, `search`, `tree` y `render` no tocan disco, base de datos ni red: reciben datos y devuelven datos.
- **Todos pueden usar `model`.** `model` contiene los tipos del dominio (Documento, Fragmento, Resultado…) y no importa nada del proyecto.

## 3. Patrones de diseño

### 3.1 Módulos profundos

La idea guía es la de Ousterhout [3]: un módulo vale por cuánto comportamiento esconde detrás de una interfaz pequeña. La fachada es el ejemplo principal. Con `Open`, `Index`, `Reconfigure`, `Search`, `Doc`, `Tree`, `Specs`, `Overview`, `Status`, `Watch` y `Close`, la CLI y la web obtienen todo el comportamiento sin saber que existen SQLite, fsnotify, goldmark o el Proveedor.

Prueba de borrado: si se borra `indexer`, el recorrido source → classify → mdparse → store reaparece en cada sitio que indexa. Por eso es un módulo y no un paso intermedio (ADR 0002).

### 3.2 Fachada y raíz de composición

- **Fachada** (patrón *Facade* [4]): el paquete `library` es la única puerta de entrada para la CLI y la web.
- **Raíz de composición** [5]: `library.Open` es el único lugar donde se construyen los objetos concretos (`store.Open`, `store.OpenConversations`, `embedding.New`, `indexer.New`, `retrieval.New`) y se conectan entre sí. El resto del código recibe sus dependencias; no las crea.

### 3.3 Interfaces definidas por quien las consume

En Go las interfaces se satisfacen implícitamente. La recomendación oficial es declararlas en el paquete que las **usa**, pequeñas y con solo los métodos que necesita [6]. Así:

- `indexer` declara `DocumentStore`, `Batch`, `EmbeddingStore` y `Embedder`.
- `retrieval` declara `Store` y `Embedder`.
- `web` declara `Library`: la parte de la fachada que usa.

Ninguno importa `store` ni `embedding` (`indexer` usa de `provider` solo los `Settings` resueltos). El `*store.Store` concreto las cumple sin saberlo.

### 3.4 Adaptador

Go no tiene tipos de retorno covariantes: `store.Begin` devuelve `*store.Batch` y la interfaz `indexer.DocumentStore` pide un `Begin` que devuelva `indexer.Batch`. La fachada resuelve el desajuste con un **adaptador** de una línea (`indexStore`, patrón *Adapter* [4]). Ese adaptador también evita una trampa conocida de Go: meter un puntero nil dentro de una interfaz, que la deja no-nil.

Los Proveedores también son adaptadores: `ollama` y `openAI` cumplen la interfaz `Embedder`. Como hay dos de verdad, el seam es real y no hipotético.

### 3.5 Seams y política de tests

Un *seam* es un punto donde se puede cambiar el comportamiento sin editar el código de ese punto [7]. Los tests se escriben solo en los seams acordados (ADR 0001 §4):

- La **fachada** (`tests/*_test.go`), con fixtures Markdown reales y un índice SQLite temporal.
- **HTTP**, con `httptest` sobre el servidor completo.
- Tests de tabla directos solo en los paquetes puros con muchos casos: `mdparse`, `classify`, `search`.
- La única costura interna es `Embedder`, con un falso determinista inyectado por `library.WithEmbedder`. Los adaptadores reales se prueban contra un `httptest.Server` que imita la API.

Como los tests no conocen la estructura interna, el refactor del ADR 0002 movió la orquestación entre paquetes sin cambiar ni un test de comportamiento.

### 3.6 Núcleo funcional, envoltorio imperativo

La lógica con muchos casos (clasificar, trocear, fusionar rankings, construir el árbol) vive en paquetes puros. Los paquetes con E/S solo leen, llaman a la lógica pura y escriben. Es el esquema *functional core, imperative shell* [8]: la lógica difícil se prueba con datos, sin preparar disco ni base de datos.

### 3.7 Opciones funcionales

`library.Open(cfg, opts ...Option)` acepta opciones como `WithEmbedder(e)`. Es el patrón de *functional options* [9]: la firma no cambia al añadir opciones, y la llamada habitual (`Open(cfg)`) no tiene que pasar nada. Los filtros de búsqueda (`Source`, `OfType`, `Spec`) siguen la misma idea.

### 3.8 SQL embebido y migraciones

- `store` es el único paquete con SQL. Las consultas viven en archivos `.sql` (`internal/store/queries/`) que se incrustan en el binario con `go:embed` [10]. Así el SQL se lee y se revisa como SQL, no como cadenas dentro de Go.
- Las migraciones (`internal/store/migrations/NNNN_*.sql`) se aplican en orden, cada una en su transacción. La versión del esquema se guarda en `PRAGMA user_version` [11], sin tabla de control.
- Se descartaron sqlc y los ORM porque no manejan bien FTS5 ni `bm25()` (ADR 0001).

### 3.9 Hipermedia con htmx

La web no es una SPA. Cada ruta devuelve HTML renderizado en el servidor con `html/template`, que escapa la salida por contexto [12].

- Si la petición trae la cabecera `HX-Request`, se devuelve solo el fragmento de página. Si no, la página completa. Así toda vista tiene URL propia y funciona al recargar o compartir: es mejora progresiva sobre hipermedia [13].
- El indicador de estado se refresca solo, con sondeo de htmx cada 4 s.
- La excepción es la Respuesta del Bibliotecario: `ask.js` envía `POST /ask` pidiendo NDJSON y pinta, según llegan, los mismos trozos de plantilla que usa la página sin JavaScript. Hasta la primera línea, el script muestra él la pregunta y su `turn` de la Conversación. Con la última llega el número de la conversación guardada: el script lo deja en el formulario y, en la página, cambia la dirección con `history.replaceState`. htmx solo envía un formulario y espera la respuesta entera.
- Plantillas, CSS y JS van incrustados con `go:embed`: no hay build de Node.
- Un middleware (`internal/web/protect.go`) envuelve todas las rutas. Rechaza con `403` cualquier `Host` que no sea `server.addr` (ni sus alias de bucle local con el mismo puerto), contra el DNS rebinding, y cualquier petición que modifica (no `GET`/`HEAD`/`OPTIONS`) sin `Origin` o `Referer` propio, contra el CSRF. `web.New` recibe por eso la dirección en la que escucha el servidor.

## 4. Flujos

### 4.1 Indexado

```mermaid
sequenceDiagram
    participant C as CLI / Watch
    participant L as Fachada
    participant I as indexer.Indexer
    participant S as source
    participant P as classify + mdparse
    participant DB as store (SQLite)
    participant Q as EmbedQueue
    C->>L: Index(ctx)
    L->>I: Run(ctx)
    Note over I: mutex: una ejecución cada vez
    I->>DB: Indexed() (hash y Tipo de cada Documento)
    I->>DB: Begin()
    loop cada .md de cada Fuente
        S->>I: Documento (contenido + SHA-256)
        alt mismo hash y mismo Tipo
            I->>I: sin cambios
        else nuevo o modificado
            I->>P: Classify(ruta), Parse(contenido)
            I->>DB: Replace(Documento, Fragmentos, enlaces)
        end
    end
    I->>DB: Delete(lo que ya no existe)
    I->>DB: Commit()
    I->>Q: Kick()
    I-->>L: IndexReport (y queda en LastIndex)
```

Puntos clave:

- **Incremental por hash.** Solo se reprocesan los Documentos cuyo SHA-256 o cuyo Tipo cambió. El Tipo puede cambiar sin tocar el archivo si se editan las reglas de Clasificación.
- **Atómico.** Todo el indexado es una transacción: o se aplica entero o no se aplica nada.
- **Tolerante.** Un archivo ilegible o que no es UTF-8 genera un aviso. Lo que estaba indexado bajo esa ruta se conserva: no poder leer algo no significa que se haya borrado.
- **Serializado.** Un mutex en `Indexer` garantiza que la CLI y el vigilante no indexan a la vez.

### 4.2 Fragmentos (troceado)

`mdparse` divide cada Documento por encabezados H1–H3. Cada Fragmento lleva:

- su **breadcrumb** (los encabezados que lo contienen);
- su **ancla**, generada igual que el id del HTML renderizado, para que el salto desde un resultado caiga en el sitio exacto.

Una sección de más de unos 800 tokens se parte por párrafos, con un solape de hasta 80 tokens. Los tokens se estiman por caracteres, sin tokenizador. Los bloques de código nunca se parten, y una línea `#` dentro de un bloque no abre sección. El troceado por estructura del documento, en vez de por tamaño fijo, mantiene cada Fragmento como una unidad de sentido. Es la práctica habitual al preparar pasajes para recuperación [14].

### 4.3 Vigilante

`source.Watch` registra con fsnotify todas las carpetas de las Fuentes, también las que se crean después. Cada evento relevante (un `.md` incluido, una carpeta, un borrado) avisa al bucle de la fachada. Ese bucle aplica un **debounce** de 300 ms: una ráfaga de cambios, como un `git checkout`, da un solo indexado. Un error del vigilante, por ejemplo una cola de eventos desbordada, provoca un reindexado por precaución. El resultado de cada reindexado se puede consultar en `Status().LastIndex`.

`Reconfigure` reapunta cada vigilante activo a las Fuentes nuevas sin parar su bucle de debounce: arranca primero el vigilante de carpetas nuevo y después detiene el anterior, de modo que si no puede vigilar una carpeta conserva lo que vigilaba.

### 4.3.1 Reconfigurar en caliente

`Library.Reconfigure(ctx, cfg, opts...)` valida `cfg`, construye el clasificador y el Proveedor, y delega en `Indexer.Reconfigure`, que toma el mismo mutex que `Run`: espera al indexado en curso, cambia las Fuentes y el clasificador y sincroniza el índice. Como `sync` borra todo Documento que ya no está en alguna Fuente, quitar una Fuente elimina sus Documentos y, por `ON DELETE CASCADE`, sus Fragmentos, vectores y enlaces. Si el indexado falla se restauran las Fuentes anteriores. Después, `Engine` entrega el Proveedor a `indexer.Embeddings` (`Use`), que es el único dueño del Proveedor vigente: la búsqueda lo pide ahí en cada consulta (`Searcher` recibe una función, no un Proveedor) y `Status` saca de ahí sus ajustes. «¿Cambió el Proveedor?» se decide por los ajustes resueltos (Adaptador, endpoint, modelo y clave efectiva), o porque se inyectó uno con `WithEmbedder`; un guardado sin cambios no toca la cola ni los vectores. `Embeddings` detiene la cola anterior y arranca otra, cuya primera ronda descarta los vectores de otros modelos; sin Proveedor los descarta antes de cambiar, y si eso falla siguen la cola y la búsqueda con el Proveedor anterior. Quien avisa (`Kick`), espera (`Wait`) o consulta el progreso no ve el cambio de cola.

### 4.4 Cola de embeddings

```mermaid
sequenceDiagram
    participant I as Indexer
    participant Q as EmbedQueue (goroutine)
    participant DB as store
    participant E as Proveedor
    I->>Q: Kick()
    Q->>DB: DropOtherModels(modelo)
    loop mientras haya pendientes
        Q->>DB: PendingChunks(modelo, batch_size)
        Q->>E: Embed(textos)
        E-->>Q: vectores
        Q->>DB: SaveEmbeddings (descarta los obsoletos)
    end
    Note over Q: fin de ronda: guarda el error y avisa a los Wait
```

- **La cola es el propio índice.** Un Fragmento sin vector del modelo actual está pendiente. No hay una cola aparte que sincronizar, y los pendientes sobreviven a un reinicio.
- **Un trabajador, rondas agrupadas.** `Kick` pide una ronda; si ya hay una pedida, no añade otra. `Wait` espera a una ronda que empiece después de la llamada, avisado por un canal y sin sondeo.
- **Vectores obsoletos.** Al guardar se comprueba que el Fragmento siga teniendo el contenido con el que se calculó. Si se reindexó mientras el Proveedor trabajaba, el vector se descarta.
- **Cambio de modelo.** Al empezar cada ronda se borran los vectores de otros modelos, porque no son comparables con los del modelo actual.
- **Aislamiento de fallos.** Si el Proveedor entra en pánico, el `recover` lo convierte en el error de la ronda: no tumba el proceso. `Close` cancela la ronda en curso con su `context`.

### 4.5 Búsqueda

```mermaid
flowchart LR
    q[consulta] --> fts[store.SearchChunks<br/>FTS5 + BM25]
    q --> emb{¿Proveedor<br/>y vectores?}
    emb -- sí --> qv[embeber consulta<br/>máx. 3 s] --> knn[search.Nearest<br/>coseno, top 50]
    emb -- no --> skip[solo texto]
    fts --> top[top 50]
    top --> rrf[search.Fuse<br/>RRF k=60]
    knn --> rrf
    rrf --> group[search.GroupByDocument<br/>mejor Fragmento por Documento]
    skip --> group
```

- **Texto completo.** Usa FTS5 de SQLite sobre los Fragmentos, con el tokenizador `unicode61 remove_diacritics 2`, que ignora mayúsculas y tildes [15]. El orden lo da `bm25()`, la función de ranking probabilístico BM25 [16], y `snippet()` marca las coincidencias. Cada palabra de la consulta se entrecomilla, de modo que el texto del usuario nunca se interpreta como operadores de FTS5.
- **Semántica.** Compara el vector de la consulta con los de los Fragmentos por similitud coseno, y solo cuentan las similitudes positivas. Es una búsqueda exacta por fuerza bruta en memoria (sin índice ANN), suficiente para unos 10.000 Fragmentos.
- **Fusión.** Junta las dos listas con **Reciprocal Rank Fusion** [17]: cada Fragmento suma 1/(k + posición) por cada lista en la que aparece, con k = 60, el valor del artículo original. RRF solo usa posiciones, así que no hay que normalizar escalas incomparables (BM25 frente a coseno).
- **Degradación.** Si no hay Proveedor ni vectores, o el Proveedor falla o tarda más de 3 s, la búsqueda devuelve solo los resultados de texto, sin error. Sin vectores ni siquiera se llama al Proveedor.

## 5. Recuperación semántica: ¿es esto un RAG?

**La búsqueda no; el Bibliotecario sí.** La búsqueda es la mitad de recuperación de un RAG, y el Bibliotecario le añade la de generación (ADR 0006).

**Qué es un RAG.** *Retrieval-Augmented Generation* lo definieron Lewis et al. (2020) [18]: un modelo generativo (seq2seq) que, antes de responder, **recupera** pasajes de un índice externo con un recuperador denso y **condiciona su generación** en ellos. La aportación es combinar dos memorias:

- la **paramétrica**: lo que el modelo aprendió en sus pesos;
- la **no paramétrica**: un índice que se puede actualizar sin reentrenar.

Las dos piezas son inseparables: sin generación es búsqueda; sin recuperación es un modelo de lenguaje a solas.

**Qué tiene Sparck.** Tiene un sistema de **recuperación híbrida**:

| Pieza de un RAG | En Sparck |
|-----------------|-----------|
| Corpus troceado en pasajes | Fragmentos por encabezados, con breadcrumb y ancla (§4.2). |
| Codificador denso de pasajes | El Proveedor de embeddings: un modelo externo, no entrenado aquí (§4.4). |
| Índice no paramétrico actualizable | Los vectores en SQLite, recalculados de forma incremental al cambiar los Documentos o el modelo. |
| Recuperador | Coseno sobre los vectores, más BM25, fusionados con RRF (§4.5). |
| Generador condicionado en lo recuperado | En el Bibliotecario: un modelo externo que responde con hasta 4 Fragmentos y los cita. En la búsqueda no hay: una persona lee los Documentos. |

Algunas precisiones respecto al artículo:

- **Recuperación densa.** Que los vectores de pasajes y consultas encuentren texto relevante sin compartir palabras es lo que mostraron Karpukhin et al. con *Dense Passage Retrieval* [19]. Sentence-BERT [20] popularizó los codificadores de frases para comparar por coseno. Library no entrena codificadores: usa los que ofrece el Proveedor configurado.
- **Híbrido en vez de solo denso.** BM25 sigue siendo muy competitivo con términos exactos (identificadores, nombres propios, ids de spec), y el propio estudio de DPR obtiene mejoras al combinarlo con la búsqueda densa [19]. Por eso aquí la búsqueda de texto se hace siempre y la semántica es un añadido opcional.

**La generación.** `librarian` toma de `retrieval` los mejores Fragmentos (`Passages`: con su texto completo y bastando alguna palabra de la pregunta), se los pasa al modelo y solo muestra la Respuesta si cita alguno de ellos. Qué modelo responde, dónde se ejecuta y qué datos salen de la máquina está en el [ADR 0006](adr/0006-bibliotecario-modelo-datos-y-citas.md).

## 6. Persistencia

Esquema (detalle en `docs/PLAN.md` y en `internal/store/migrations/`):

- `documents`: un Documento por Fuente y ruta, con su hash, Tipo, Título, id de spec, frontmatter (JSON) y fecha de modificación.
- `chunks`: los Fragmentos, con orden, breadcrumb, ancla, contenido y tokens estimados.
- `chunks_fts`: tabla virtual FTS5 de **contenido externo** sobre `chunks` [15]. Unos disparadores la mantienen sincronizada en cada inserción, borrado y actualización.
- `embeddings`: un vector por Fragmento y modelo, guardado como BLOB de float32 en little-endian. Un disparador lo borra junto con su Fragmento.
- `links`: los enlaces entre Documentos. Se guarda la **ruta** de destino, no su id: un enlace a un Documento que aún no se ha indexado cuenta en cuanto aparezca.

Ajustes de conexión:

- **WAL** (`journal_mode=WAL`) [21]: los lectores, como la web buscando, no esperan al escritor (el indexado o la cola). Como contrapartida, el índice debe estar en un disco local, porque WAL no funciona sobre sistemas de archivos de red.
- **`busy_timeout` de 10 s**: si dos escritores coinciden, el segundo espera turno en lugar de fallar con `database is locked`.

Se usa `modernc.org/sqlite`, una traducción a Go puro de SQLite. Así el binario compila **sin cgo** para Linux, macOS y Windows.

### Conversaciones

`conversations.db` es un segundo SQLite, junto al índice y aparte de él porque el índice se puede borrar y rehacer (ADR 0008). Tiene sus propias migraciones (`internal/store/conversation_migrations/`) y sus tablas `conversations` (el número, que no se reutiliza) y `turns`. `librarian` declara la interfaz `History`, que cumple `*store.Conversations`, y es quien decide qué se guarda. La lista de `/ask` (`Conversations` en la fachada) trae todas; el límite de 30 y el recorte del nombre son de la web. Si el archivo no se puede abrir, la biblioteca funciona sin él.

## 7. Concurrencia

| Goroutine | Quién la arranca | Cómo termina |
|-----------|------------------|--------------|
| Trabajador de `EmbedQueue` | `Open`, si hay Proveedor | `Close` → `Shutdown`: cancela su `context` y espera a que termine. |
| Bucle de eventos de fsnotify | `Watch` | Cancelando el `ctx` de `Watch` o con `Close`; el canal `done` confirma la salida. |
| Bucle de debounce de `Watch` | `Watch` | Igual; `Close` espera a ambos bucles. |
| Peticiones HTTP | `net/http` | Apagado ordenado con `Shutdown` al recibir Ctrl+C. |

Sincronización:

- Un mutex serializa `Indexer.Run`.
- Otro mutex protege el último indexado y el estado de la cola.
- Los avisos usan canales con buffer 1 y envío no bloqueante, de modo que varios avisos seguidos se agrupan en uno.
- La base de datos (WAL + `busy_timeout`) resuelve la concurrencia entre lecturas y escrituras.

La suite pasa con el detector de carreras (`go test -race`), que forma parte del CI.

## 8. Calidad y entrega

- `scripts/check.sh` ejecuta `gofmt`, `go vet` y `go test -race`.
- El hook `pre-push` (`.githooks/`, el de Ariadna) lo ejecuta, como campo `validate` de `.ariadna/autopilot.json`, antes de cada push y lo cancela si algo falla. Se activa una vez por clon con `git config core.hooksPath .githooks`.
- El CI (`.github/workflows/ci.yml`) ejecuta el mismo script en cada push a `main` y en cada pull request, y compila sin cgo para linux, darwin y windows en amd64 y arm64.
- Se trabaja trunk-based: commits atómicos directamente en `main`, protegidos por el hook y el CI.

## Referencias

1. Go Team. *Organizing a Go module*. https://go.dev/doc/modules/layout
2. Go Team. *Go 1.4 Release Notes: Internal packages*. https://go.dev/doc/go1.4#internalpackages
3. Ousterhout, J. (2018). *A Philosophy of Software Design*. Yaknyam Press. Capítulo 4, «Modules Should Be Deep».
4. Gamma, E., Helm, R., Johnson, R., Vlissides, J. (1994). *Design Patterns: Elements of Reusable Object-Oriented Software*. Addison-Wesley. Patrones *Facade* y *Adapter*.
5. Seemann, M. (2011). *Composition Root*. https://blog.ploeh.dk/2011/07/28/CompositionRoot/
6. Go Team. *Go Code Review Comments: Interfaces*. https://go.dev/wiki/CodeReviewComments#interfaces
7. Feathers, M. (2004). *Working Effectively with Legacy Code*. Prentice Hall. Capítulo 4, «The Seam Model».
8. Bernhardt, G. (2012). *Functional Core, Imperative Shell*. Destroy All Software. https://www.destroyallsoftware.com/screencasts/catalog/functional-core-imperative-shell
9. Cheney, D. (2014). *Functional options for friendly APIs*. https://dave.cheney.net/2014/10/17/functional-options-for-friendly-apis
10. Go Team. *Package embed*. https://pkg.go.dev/embed
11. SQLite. *PRAGMA user_version*. https://www.sqlite.org/pragma.html#pragma_user_version
12. Go Team. *Package html/template*. https://pkg.go.dev/html/template
13. Gross, C., Stepinski, A., Akşimşek, D. (2023). *Hypermedia Systems*. https://hypermedia.systems/ y documentación de htmx: https://htmx.org/docs/
14. Lewis, P. et al. (2020), ver [18]: el índice de Wikipedia se divide en pasajes disjuntos de 100 palabras; la granularidad del pasaje es una decisión de diseño del recuperador.
15. SQLite. *SQLite FTS5 Extension* (tokenizador `unicode61`, tablas de contenido externo, `bm25()`, `snippet()`). https://www.sqlite.org/fts5.html
16. Robertson, S., Zaragoza, H. (2009). *The Probabilistic Relevance Framework: BM25 and Beyond*. Foundations and Trends in Information Retrieval 3(4), 333–389. https://doi.org/10.1561/1500000019
17. Cormack, G. V., Clarke, C. L. A., Büttcher, S. (2009). *Reciprocal Rank Fusion Outperforms Condorcet and Individual Rank Learning Methods*. SIGIR '09, 758–759. https://doi.org/10.1145/1571941.1572114
18. Lewis, P. et al. (2020). *Retrieval-Augmented Generation for Knowledge-Intensive NLP Tasks*. NeurIPS 2020. https://arxiv.org/abs/2005.11401
19. Karpukhin, V. et al. (2020). *Dense Passage Retrieval for Open-Domain Question Answering*. EMNLP 2020. https://doi.org/10.18653/v1/2020.emnlp-main.550
20. Reimers, N., Gurevych, I. (2019). *Sentence-BERT: Sentence Embeddings using Siamese BERT-Networks*. EMNLP-IJCNLP 2019. https://arxiv.org/abs/1908.10084
21. SQLite. *Write-Ahead Logging*. https://www.sqlite.org/wal.html
