# Glosario

Vocabulario del dominio de Sparck. Los documentos para personas usan el término en castellano y en mayúscula cuando es un concepto del dominio (Fuente, Documento, Fragmento…). El código usa la traducción al inglés de la columna **Código**.

## Contenido

**Biblioteca** · Código: `Library`
El conjunto de Fuentes que se indexan y se consultan juntas, con su índice. Se abre con `library.Open` a partir de un `sparck.yaml`. No confundir con el producto: la herramienta se llama Sparck y lo que abre es una Biblioteca.
_Evitar_: repositorio, wiki.

**Fuente** · Código: `Source`, `SourceConfig`
Una carpeta raíz con Markdown, declarada en `sources` con un nombre único, una ruta y patrones `include`/`exclude`. El nombre de la Fuente forma parte de las URLs de sus Documentos.
_Evitar_: repo, carpeta (una Fuente puede no ser un repo, y no todas las carpetas son Fuentes).

**Documento** · Código: `Document`, `DocKey` (identidad), `DocRef` (referencia para enlazar)
Un archivo `.md` de una Fuente que encaja con sus patrones. Se identifica por Fuente y ruta relativa (con `/` como separador).
_Evitar_: archivo, página.

**Título** · Código: `Title`
Nombre legible de un Documento: el `title` del frontmatter; si no hay, el primer H1 fuera de bloques de código; si tampoco, el nombre del archivo sin extensión.

**Frontmatter** · Código: `Frontmatter`
Bloque YAML inicial delimitado por `---`. Se guarda con el Documento y no se renderiza.

**Fragmento** · Código: `Chunk`; `Passage` cuando se le da al Bibliotecario, con su texto completo y lo necesario para citarlo
Una sección de un Documento delimitada por encabezados H1–H3, o un trozo de ella si pasa de unos 800 tokens (se parte por párrafos con solape). Es la unidad que se indexa, se embebe y se encuentra. El texto anterior al primer encabezado forma su propio Fragmento.
_Evitar_: chunk (en textos en castellano), sección (una sección larga puede dar varios Fragmentos).

**Breadcrumb** (ruta de encabezados) · Código: `Breadcrumb`
Los encabezados que contienen a un Fragmento, unidos por ` › `. Por ejemplo: «Constitución › Principios › I. Biblioteca primero».

**Ancla** · Código: `Anchor`
El id del encabezado de un Fragmento en el HTML renderizado (esquema de GitHub, único dentro del Documento). Permite saltar a la sección exacta.

**Enlace** y **Backlink** · Código: `Links`, `Backlinks`
Un enlace es un vínculo relativo de un Documento a otro `.md` de la misma Fuente; se guarda la ruta de destino. Los backlinks de un Documento son los Documentos que lo enlazan.

## Clasificación

**Tipo** · Código: `Type`
La categoría de un Documento: `constitution`, `spec`, `plan`, `tasks`, `spec-artifact`, `skill`, `doc` o las que defina la configuración. `doc` es el Tipo de lo que ninguna regla clasifica.
_Evitar_: categoría, clase.

**Clasificación** y **regla de Clasificación** · Código: `classify.Classifier`, `ClassifyRule`
Asignar un Tipo a un Documento mediante reglas glob ordenadas sobre su ruta relativa; gana la primera que encaja. Si la configuración define reglas, sustituyen a las de por defecto.

**Spec**, **id de spec** y **slug** · Código: `SpecID`, `SpecSlug`, `SpecGroup`
Una spec es la carpeta `specs/<id>-<slug>/` y los Documentos que contiene (spec, plan, tareas y demás artefactos). Su id es la parte numérica (`001`) y su slug, el resto (`login`).

**Artefacto de spec** · Código: Tipo `spec-artifact`
Un Documento dentro de la carpeta de una spec que no es ni `spec.md` ni `plan.md` ni `tasks.md`.

## Índice

**Índice** · Código: `store.Store`
La base SQLite local (`index.path`) con los Documentos, sus Fragmentos, el índice de texto completo, los vectores y los enlaces.

**Indexado** · Código: `Library.Index`, `indexer.Indexer`
Sincronizar el índice con el disco. Es incremental: solo se reprocesan los Documentos nuevos o modificados (por hash de contenido o por cambio de Tipo), y se eliminan los que ya no existen. Ocurre en una transacción y nunca hay dos a la vez.

**Informe de indexado** · Código: `IndexReport`
Cuántos Documentos se añadieron, modificaron, borraron y quedaron sin cambios, más los avisos.

**Aviso** · Código: `Warnings`
Un archivo o carpeta que no se pudo leer o no es UTF-8 válido. No detiene el indexado, y lo que había indexado bajo esa ruta se conserva.

**Último indexado** · Código: `Status.LastIndex`, `IndexRun`
El indexado terminado más reciente, lo haya lanzado quien lo haya lanzado (la CLI, `serve`, el vigilante): cuándo terminó, su informe y su error.

**Vigilante** · Código: `Library.Watch`
Mientras `sparck serve` está activo, observa las Fuentes y reindexa cuando cambian (agrupa las ráfagas de cambios con un debounce de 300 ms).
_Evitar_: watcher (en textos en castellano).

## Búsqueda

**Búsqueda de texto** · Código: `store.SearchChunks`
Búsqueda de texto completo (FTS5, BM25) sobre los Fragmentos, sin distinguir mayúsculas ni tildes.

**Búsqueda semántica** · Código: `retrieval.Searcher`, `search.Nearest`
Los Fragmentos cuyos vectores más se parecen (por coseno) al de la consulta. Solo existe si hay Proveedor y vectores calculados.

**Búsqueda híbrida** y **fusión RRF** · Código: `retrieval.Searcher.Search`, `search.Fuse`
Combinar las 50 primeras posiciones de la búsqueda de texto y las 50 de la semántica con Reciprocal Rank Fusion (k = 60). Si la semántica no está disponible, la búsqueda es solo de texto, sin error.

**Resultado** · Código: `Result` (alias de `model.Hit`)
Un Documento encontrado, representado por su mejor Fragmento, con su breadcrumb, su ancla y un snippet. Cada Documento aparece una vez.

**Snippet** · Código: `Snippet`, `Span`
Un extracto del Fragmento, partido en tramos de contexto y de coincidencia (estos se resaltan). En un resultado solo semántico es el arranque del Fragmento, sin resaltar.

**Filtro** · Código: `Filter`, `Source(...)`, `OfType(...)`, `Spec(...)`
Restringe una búsqueda por Fuente, Tipo o id de spec. Si se pasan varios, se combinan con AND.

## Embeddings

**Proveedor** · Código: `provider.Provider` (entrada del catálogo), `Embedder`
El servicio de IA que se elige, para los embeddings y, por separado, para el Bibliotecario: Ninguno, OpenAI, Ollama, Otro compatible con OpenAI o, solo para el Bibliotecario, GitHub Copilot. El catálogo de Proveedores fija para cada uno su Adaptador, su endpoint por defecto, si exige clave o endpoint, si sabe listar modelos y la ayuda que se muestra cuando falla; y, para cada uso (`Purpose`: embeddings o Bibliotecario), su modelo recomendado y su Credencial. Los tests inyectan uno falso con `WithEmbedder`.
_Evitar_: opción preparada, preset; modelo (el modelo es una propiedad del Proveedor).

**Adaptador** · Código: `embeddings.provider` (YAML), `embedding.New`
El protocolo con el que Sparck habla con un Proveedor: `ollama`, `openai` (también los servidores compatibles) o `none` (desactivado). Es lo que guarda la clave `embeddings.provider` del YAML, que conserva ese nombre por compatibilidad; el Proveedor se deduce del Adaptador y del endpoint.
_Evitar_: Proveedor (para el protocolo), driver.

**Causa del fallo** · Código: `provider.Cause`, `EmbeddingsStatus.Cause`
La clasificación cerrada de por qué falló un Proveedor: sin conexión, clave rechazada, modelo inexistente u otro error. Es lo único del error que sale de la biblioteca (el texto puede traer una clave y va solo al registro). El estado, «Probar conexión», «Comprobar» y el Bibliotecario muestran la misma causa con la ayuda que el catálogo da a ese Proveedor.
_Evitar_: mensaje de error (para lo que se muestra).

**Credencial** · Código: `api_key_ref`, `SaveCredential`, `credentials.json`
Una clave de API guardada fuera del YAML, con nombre, en la carpeta de usuario. El Bibliotecario y los embeddings tienen cada uno las suyas. El YAML solo la referencia por su nombre; la interfaz solo muestra sus últimos caracteres.

**Modelo** · Código: `Embedder.Model()`
Identifica los vectores. Los vectores de modelos distintos no son comparables: si cambia el modelo, los anteriores se descartan y se recalculan.

**Embedding** (vector) · Código: `ChunkEmbedding`, `ChunkVector`
El vector de un Fragmento. Se calcula a partir del texto «Título › breadcrumb», una línea en blanco y el contenido.

**Pendiente** · Código: `EmbeddingsStatus.Pending`, `PendingChunk`
Un Fragmento que aún no tiene vector del modelo actual. Los pendientes son la cola: viven en el propio índice y sobreviven a los reinicios.

**Cola de embeddings** y **ronda** · Código: `indexer.EmbedQueue`, `Kick`, `Wait`
Un trabajador en segundo plano que, en cada ronda, embebe por lotes (`batch_size`) los pendientes hasta que no queda ninguno o el Proveedor falla. Tras cada indexado se pide una ronda. La causa del fallo de la última ronda se muestra en el estado (ver Causa del fallo).

## Bibliotecario

**Bibliotecario** · Código: `Librarian`
Quien responde preguntas sobre la Biblioteca: recupera los Fragmentos que hablan de la pregunta y un modelo redacta la Respuesta solo con ellos. Tiene su propio Proveedor y su propio modelo (sección `librarian` del YAML), aparte de los de embeddings. Ver ADR 0006.
_Evitar_: chat, bot, asistente.

**Personaje** · Código: `character`
El dibujo con el que se muestra el Bibliotecario: cuervo (`raven`, por defecto), ratón de biblioteca (`mouse`), búho (`owl`), zorro (`fox`) o tortuga (`turtle`). Lo elige cada persona en Ajustes y se recuerda en su navegador; no cambia cómo responde ni su nombre. Su cara y su postura muestran el estado de la pregunta: reposo, buscando (`searching`), encontrado (`found`) o sin respuesta (`none`).
_Evitar_: avatar, mascota.

**Respuesta** · Código: `Answer`
Lo que el Bibliotecario redacta para una pregunta, con al menos una Cita válida, sin HTML, imágenes ni enlaces que no sean sus Citas. Sin ninguna no hay Respuesta: el Bibliotecario dice que no lo encuentra. Se ve mientras se escribe, a partir de su primera Cita válida; si se para o el Proveedor falla a medias, queda lo escrito, marcado como interrumpido o con la Causa del fallo.
_Evitar_: resultado (es lo que devuelve la búsqueda).

**Desenlace** · Código: `outcome`
Cómo ha terminado una pregunta de la Conversación: encontrada (`found`), sin respuesta (`none`), fallida (`failed`) o interrumpida (`interrupted`). Lo marca el servidor; el Personaje lo traduce a su estado.

**Cita** · Código: `Citation`
La referencia de una Respuesta a uno de los Fragmentos que se enviaron al modelo; enlaza a su Ancla. La de un Documento que ya no está en la biblioteca se sigue viendo, sin enlace. Una referencia a un Fragmento que no se envió no es una Cita y se descarta. Mientras la Respuesta se escribe, la primera Cita es lo que permite empezar a mostrarla.

**Conversación** · Código: `Conversation`; `Turn`, cada una de sus preguntas con lo contestado; `SavedTurn`, una guardada; `ConversationSummary`, una en la lista
Las preguntas y Respuestas seguidas de una página abierta, que permiten repreguntar: desde la segunda pregunta, el modelo la reescribe con la Conversación para que se entienda sola, y con eso se busca y se responde. Sus preguntas con Respuesta terminada se guardan en el equipo y la conversación tiene un número y una dirección, `/ask/<número>`, con la que se vuelve a ella y se sigue; la página «Bibliotecario» las lista con su primera pregunta guardada y la fecha de la última; lo demás solo dura mientras se ve. Lo anterior que se ve viaja desde el navegador en cada pregunta. «Nueva conversación» empieza otra, vacía. Se puede borrar, una o todas, y su texto no queda en el archivo. Ver ADR 0008.
_Evitar_: Hilo.

## Lectura

**Árbol de navegación** · Código: `Tree`, `TreeNode`
Los Documentos organizados por Fuente → Tipo → carpetas → Documento.

**Vista general** · Código: `Overview`
La página de inicio: cada Fuente con sus Documentos por Tipo, más los 10 Documentos modificados más recientemente.

**Índice de contenidos (TOC)** · Código: `TOCEntry`
Los encabezados H1–H4 de un Documento renderizado, con sus ids.
_Evitar_: «índice» a secas, que es la base SQLite.

**Estado** · Código: `Status`
El número de Documentos y Fragmentos, el último indexado y el progreso de los embeddings (modelo, embebidos, pendientes, último error).

**Ruta de un Documento** · Código: `DocRoute`
La URL de la app que muestra un Documento: `/doc/<Fuente>/<ruta>`, con cada parte escapada.
