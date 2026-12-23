# Producto

Sparck es una biblioteca local de documentación Markdown. Reúne en una sola aplicación web, que cada persona ejecuta en su máquina, los Documentos de una o varias Fuentes. Los clasifica por Tipo y ofrece lectura cómoda y búsqueda híbrida: texto completo siempre y, opcionalmente, semántica. Es un único binario Go con SQLite y htmx, sin servicios que levantar. Vocabulario en [GLOSSARY.md](GLOSSARY.md). El nombre homenajea a Karen Spärck Jones (ver [README](README.md#por-qué-sparck)).

## Para quién

Equipos que trabajan con flujos spec-driven (speckit y similares) y agentes, y que acumulan cientos o miles de `.md`: specs, planes, tareas, la constitución, skills, ADRs, tickets… Necesitan ver qué es cada cosa y encontrar lo que habla de un tema aunque no usen las mismas palabras.

## Qué hace

- **Indexa** las Fuentes de `sparck.yaml` respetando `include`/`exclude`. Clasifica cada Documento por Tipo y extrae su id de spec, su Título, su frontmatter, sus Fragmentos y sus enlaces.
- **Reindexa** de forma incremental (por hash) y, con `serve`, en caliente cuando cambian archivos.
- **Lee**: árbol de navegación, Markdown renderizado (tablas, listas de tareas, código resaltado, mermaid), índice de contenidos, backlinks, metadatos y frontmatter, página de specs e inicio con contadores por Tipo y recientes.
- **Busca** en vivo, con resultados agrupados por Documento, snippet resaltado y salto a la sección. Se puede filtrar por Fuente, Tipo e id de spec.
- **Responde preguntas** (el Bibliotecario), si tiene Proveedor: solo con lo que dicen los Documentos y citando la sección.
- **Muestra el estado**: Documentos, Fragmentos, embeddings embebidos y pendientes, y el último error del Proveedor como causa clasificada (sin conexión, clave rechazada, modelo inexistente u otro error) con la ayuda de ese Proveedor para resolverla, nunca su texto: el detalle va solo al registro.

## Contratos

Lo que otros (personas, scripts, enlaces guardados) pueden dar por fijo. Cambiar algo de esta sección es un cambio de producto y se refleja aquí.

### CLI

| Comando | Efecto | Salida |
|---------|--------|--------|
| `sparck [-config sparck.yaml] [serve [-no-open]]` | Sin subcomando equivale a `serve`. Indexa, vigila las Fuentes y sirve la web en `server.addr` hasta Ctrl+C. | Informe de indexado y la URL. |
| `sparck index` | Indexa y espera a los embeddings pendientes, si hay Proveedor. | `añadidos N, modificados N, borrados N, sin cambios N`; avisos por stderr. |
| `sparck search [-source F] [-type T] [-spec ID] <consulta>` | Busca en el índice. | Una línea por resultado: puntuación, `[Tipo] Título (Fuente:ruta#ancla)`, breadcrumb y snippet con las coincidencias entre corchetes. |
| `sparck -version` | Muestra la versión del binario (`dev` en una compilación local) y termina. | `sparck <versión>`; la web la enseña al pie. |

- Código de salida: `0` si va bien, `1` si hay un error (configuración, índice, búsqueda), `2` si el uso es incorrecto (comando desconocido, falta la consulta).
- La configuración se busca en este orden: `-config ruta`; `sparck.yaml` en la carpeta actual; `sparck.yaml` en la carpeta de usuario (`os.UserConfigDir()/sparck`: `~/.config/sparck/` en Linux, `~/Library/Application Support/sparck/` en macOS, `%AppData%\sparck` en Windows). Si no existe ninguno, se usan los valores por defecto con cero Fuentes y el índice va a la carpeta de usuario. Si `-config` apunta a una ruta que no existe, se arranca igual en limpio (cero Fuentes), pero con esa ruta como destino: `serve` avisa de «configuración nueva en <ruta>», el archivo se crea al guardar y el índice va en `.sparck/index.db` junto a él. Un archivo que existe pero es inválido sigue siendo un error.
- `serve` abre el navegador en la dirección del servidor, salvo con `-no-open`; si no puede abrirlo, avisa y sigue. Si `server.addr` ya está ocupada por otra instancia de Sparck (responde a `/status` con la cabecera `X-Sparck`), abre el navegador en ella, lo dice y termina con `0`; si la ocupa otro programa, termina con `1` y sugiere cambiar `server.addr`.
- Sin Fuentes configuradas, `sparck index` y `sparck search` terminan con `1` y un mensaje que remite a `sparck serve`; `serve` arranca igualmente.
- Si el Proveedor falla, `sparck index` lo avisa pero termina con `0`: el índice de texto ya está listo.

### Configuración (`sparck.yaml`)

| Clave | Por defecto | Notas |
|-------|-------------|-------|
| `server.addr` | `127.0.0.1:7777` | |
| `index.path` | `.sparck/index.db` | Relativa al archivo de configuración. Debe estar en un disco local (WAL). |
| `sources[]` | ninguna | Cero Fuentes es válido (la biblioteca queda vacía). |
| `sources[].name` | — | Obligatorio, único, sin `/`. |
| `sources[].path` | — | Obligatorio; carpeta existente; relativa al archivo de configuración. |
| `sources[].include` | `**/*.md` | |
| `sources[].exclude` | — | Se **suma** a `**/.git/**`, `**/node_modules/**`, `**/bin/**`, `**/obj/**`. |
| `classify[]` | reglas speckit | `{pattern, type}` en orden; gana la primera. Si se definen, sustituyen a las de por defecto. |
| `embeddings.provider` | `none` | `none`, `ollama` u `openai`. |
| `embeddings.model` | — | Obligatorio si hay Proveedor. |
| `embeddings.endpoint` | según el Proveedor | `http://localhost:11434` (Ollama), `https://api.openai.com/v1` (OpenAI). |
| `embeddings.api_key_env` | — | **Nombre** de la variable de entorno con la clave; la clave nunca va en el YAML. Si la variable tiene valor, gana sobre `api_key_ref`. |
| `embeddings.api_key_ref` | — | **Nombre** de una clave guardada en `credentials.json` (misma carpeta de usuario que el YAML: `~/.config/sparck/` en Linux, `~/Library/Application Support/sparck/` en macOS, `%AppData%\sparck` en Windows). Es lo que escribe la interfaz al pegar una clave. Si la clave no existe en el archivo, la configuración es inválida. |
| `embeddings.batch_size` | `32` | Fragmentos por petición al Proveedor. |
| `librarian.provider` | `none` | `none`, `ollama` u `openai`. El Proveedor del Bibliotecario, aparte del de embeddings. |
| `librarian.model` | — | Obligatorio si hay Proveedor. Recomendado en Ollama: `granite4.2:3b`. |
| `librarian.endpoint` | según el Proveedor | Como `embeddings.endpoint`. |
| `librarian.api_key_env`, `librarian.api_key_ref` | — | Como los de `embeddings`, con la misma prioridad y Credenciales con nombres propios. |

Una configuración inválida hace fallar el arranque con un mensaje que nombra el campo.

**Aplicar cambios sin reiniciar.** La fachada ofrece `Reconfigure(cfg)`: valida la configuración nueva y, si es válida, la aplica con la aplicación en marcha; si no, devuelve el error y no cambia nada. Cambia las Fuentes y las reglas de Clasificación y reindexa, de modo que los Documentos (y sus Fragmentos, vectores y enlaces) de una Fuente quitada desaparecen del índice y los de una nueva aparecen en la búsqueda. Si cambia el Proveedor de embeddings o su modelo, los vectores del modelo anterior se invalidan y se recalculan en segundo plano; la búsqueda por texto sigue funcionando mientras tanto. El vigilante de cambios pasa a seguir las Fuentes nuevas y deja las quitadas. `server.addr` e `index.path` no se aplican en caliente.

**Guardar.** La configuración se escribe entera de forma atómica (archivo temporal y renombrado) y se crea la carpeta si no existe; volver a cargar el archivo da la misma configuración. Los comentarios de un archivo escrito a mano se pierden al guardar: la fachada permite saber de antemano si el archivo los tiene.

**Secretos.** Las claves pegadas en la interfaz van a `credentials.json` (JSON `nombre → clave`), con permisos `0600` y escritura atómica; el YAML solo guarda el nombre (`api_key_ref`). Orden de resolución de la clave: variable de entorno de `api_key_env` (si tiene valor), clave `api_key_ref` de `credentials.json`. El Bibliotecario guarda las suyas con nombres propios (`librarian-openai` y `librarian-openai-compatible`), aparte de las de embeddings. Ninguna respuesta HTTP contiene una clave: la interfaz solo muestra sus últimos 4 caracteres (y nada si la clave es corta). Guardar una clave nueva con el mismo nombre se aplica al Proveedor en el siguiente `Reconfigure`.

**Probar el Proveedor.** La fachada ofrece `TestEmbeddings(cfg, clave)` (embebe un texto corto) y `EmbeddingModels(cfg, clave)` (Ollama: modelos instalados, `GET /api/tags`; compatibles con OpenAI: `GET /models`), sin tocar la configuración vigente. Los fallos se distinguen con `errors.Is`: `ErrUnreachable` (sin conexión), `ErrUnauthorized` (401/403, clave inválida), `ErrModelNotFound` (404, o 400 que menciona el modelo) y `ErrNoModelList` (el Proveedor no publica la lista). `CanListModels(cfg)` dice si el Proveedor puede listar. `LibrarianModels(cfg, clave)` lista los del Bibliotecario de la misma forma.

**Proveedores.** Un catálogo fija los Proveedores que se ofrecen: Ninguno, OpenAI, Ollama, Otro compatible con OpenAI y, solo para el Bibliotecario, GitHub Copilot. Para cada uno, su Adaptador, su endpoint por defecto, si exige clave o endpoint, si sabe listar modelos, el nombre de su Credencial y la ayuda que se muestra por cada causa de fallo (para Ollama: instalarlo y arrancarlo desde ollama.com si no responde; `ollama pull <modelo>` si no tiene el modelo). Sparck no instala ni descarga nada. Las reglas viven en `internal/provider/providers.json` y la presentación de la web (nombre, descripción, etiquetas, enlaces, comando, ejemplos) en `internal/web/providers.json`, ambos embebidos: añadir un Proveedor es añadir sus datos, salvo que necesite un Adaptador nuevo. Un JSON mal formado (campo desconocido, id repetido o vacío, causa de fallo inexistente, entrada sin nombre) detiene el arranque. Las mismas reglas valen para el formulario y para un YAML escrito a mano. Un YAML que apunte a `models.github.ai` (GitHub Models, retirado el 30 de julio de 2026) se trata como «Otro compatible con OpenAI». La web tiene una única tabla de presentación por Proveedor (nombre, descripción, etiquetas, icono, preparación, enlaces, comando y ejemplos); Ollama y OpenAI llevan su logo de marca (SVG monocromo embebido, con su origen y licencia anotados) y el único Proveedor recomendado es Ollama. Se retira `GET /settings/embeddings/fields`. El catálogo distingue para qué sirve cada Proveedor (embeddings o Bibliotecario): el modelo recomendado, las sugerencias y el nombre de la Credencial son propios de cada uso, igual que los textos, enlaces y ejemplos de la web. Para el Bibliotecario recomiendan modelo Ollama (`granite4.2:3b`) y Copilot (`auto`).

### Web

| Ruta | Contenido |
|------|-----------|
| `GET /` | Inicio: Fuentes con contadores por Tipo y Documentos recientes. Sin Fuentes redirige (`303`) a `/welcome`. |
| `GET /welcome`, `POST /welcome` | Bienvenida, «Paso 1 de 3 · Tu carpeta»: pide la carpeta del proyecto (el nombre se propone a partir de ella). Al guardar, aplica la configuración con `Apply`, la escribe y redirige (`303`, o `HX-Redirect` con htmx) al paso 2, `/welcome/embeddings`. Con Fuentes ya configuradas, `GET` redirige a `/`. |
| `GET /welcome/embeddings`, `GET /welcome/embeddings/<proveedor>` | Paso 2 de la bienvenida, opcional: «Paso 2 de 3 · Búsqueda por significado», una frase que explica qué se gana, el mismo catálogo y el mismo detalle que en Ajustes (con los enlaces apuntando a `/welcome/embeddings…`) y «Saltar por ahora», que lleva a `/welcome/librarian`. Un id desconocido da `404`. Ni el catálogo ni el detalle redirigen aunque ya haya Fuentes. Sin JavaScript funciona igual. |
| `GET /welcome/librarian`, `GET /welcome/librarian/<proveedor>` | Paso 3 de la bienvenida, opcional: «Paso 3 de 3 · Bibliotecario», una frase que explica qué se gana, el mismo catálogo y el mismo detalle que en Ajustes (con los enlaces apuntando a `/welcome/librarian…`) y «Saltar por ahora», que lleva a `/`. Un id desconocido da `404`. Ni el catálogo ni el detalle redirigen aunque ya haya Fuentes. Sin JavaScript funciona igual. |
| `GET /settings`, `POST /settings` | Ajustes: muestra el archivo de configuración en uso (y avisa si tiene comentarios, que se perderían al guardar) y permite ver, añadir, editar (`include`/`exclude`) y quitar Fuentes. Sin desplegable de Proveedor: muestra una tarjeta resumen con el Proveedor vigente, su marca y «Cambiar» hacia `/settings/embeddings`, y otra «Bibliotecario» con su Proveedor, su modelo, «Cambiar» hacia `/settings/librarian` y el selector de Personaje, también sin Proveedor: un grupo de opciones de radio (cuervo, ratón de biblioteca, búho, zorro y tortuga) con el vigente marcado. Con JavaScript se aplica al elegir; sin él, con «Guardar». Campos repetidos por fila (`name`, `path`, `include`, `exclude`); `action=add` añade una fila vacía sin guardar, `remove=<fila>` quita esa fila y guarda. Los errores de validación salen en castellano junto al campo (`422`); nada se escribe si hay alguno, y el YAML se escribe después de aplicar con `Reconfigure`, nunca antes; si aplicar o escribir falla, `422` con un aviso general (también en `/welcome`), no un `500`. Las rutas se guardan absolutas. |
| `POST /settings/embeddings` | Campo oculto `context`: `welcome` si el formulario viene del paso 2 (el detalle guardado muestra «Continuar» hacia `/welcome/librarian` en lugar de «Volver a Ajustes», y los `422` se pintan en el detalle o catálogo de la bienvenida); cualquier otro valor se trata como Ajustes. Guarda el Proveedor de embeddings: `provider` (el Proveedor del catálogo: `none`, `openai`, `ollama` u `other`), `endpoint` (solo `ollama` y `other`), `model`, `api_key` (en blanco conserva la guardada) y `api_key_env`. Cada Proveedor fija su Adaptador y su endpoint: `openai` = `openai` con el endpoint por defecto; `other` pide endpoint. Responde con el detalle del Proveedor: si va bien, el formulario se sustituye por una tarjeta «Activado» con el avance del cálculo (`GET /settings/embeddings/progress`; «Solo texto» no lleva avance) y un único botón, «Volver a Ajustes» (o «Continuar» desde la bienvenida), y `422` con cada error junto a su campo si no (un `provider` desconocido pinta el catálogo con `422`). Valida una sola vez, dentro de `Apply` (`422`, errores junto al campo: modelo, dirección, clave; las reglas viven en el catálogo de Proveedores), y aplica con `Reconfigure` antes de escribir el YAML: si aplicar falla, también `422` y el archivo no cambia. Guarda la clave en `credentials.json` solo con la configuración ya validada, y antes de aplicar (el Proveedor la lee de ahí): si aplicar falla, la clave nueva queda guardada aunque el YAML no cambie. Si se aplica pero el YAML no se puede escribir, `422` con un aviso de que se perderá al reiniciar, escribe el YAML con `api_key_ref` (cada Proveedor tiene su propia clave: `openai` u `openai-compatible`, para no enviar a un Proveedor la clave de otro) y responde `HX-Trigger: sparck:refresh-status`. |
| `GET /settings/embeddings` | Catálogo de Proveedores: Ollama en «Recomendado»; OpenAI, «Otro compatible con OpenAI» y «Solo texto» en «Otras opciones». Cada tarjeta lleva logo o icono, descripción, etiquetas y un enlace a su detalle; la del Proveedor vigente dice «Conectado» (si el estado no tiene causa de fallo) o «Con problemas» con la causa y la ayuda del catálogo. «Solo texto» no lleva marca. Sin JavaScript funciona igual. |
| `GET /settings/embeddings/<proveedor>` | Detalle guiado del Proveedor del catálogo (`ollama`, `openai`, `other`, `none`; otro id da `404`) con los pasos como tarjetas plegables (todas abiertas salvo «Prepáralo» cuando ese Proveedor ya es el configurado, y no es «Solo texto») «Prepáralo» (texto, enlaces a su documentación y comando para copiar), «Conexión» (con «Comprobar»; solo si pide dirección o clave: la dirección va plegada si tiene una por defecto y abierta si es obligatoria; la variable de entorno, plegada en todo Proveedor que pide clave; un plegable se abre solo si trae un valor distinto del de por defecto o un error), «Modelo» (las sugerencias del catálogo y un campo libre hasta que se comprueba el Proveedor; después, su lista) y «Guardar y activar» (con «Probar conexión», opcional). |
| `POST /settings/embeddings/test` | «Probar conexión»: parcial con el resultado en castellano (funciona, sin conexión, clave rechazada, modelo inexistente u otro error, con la ayuda del Proveedor para esa causa; en `ollama` y `other` sugiere además revisar la dirección). No guarda nada. Nunca muestra el texto del error del Proveedor, que podría repetir la clave: se registra en el log. Usa la clave con la misma prioridad que al guardar (la variable de `api_key_env` gana a la tecleada). |
| `GET /settings/embeddings/progress` | Parcial del avance del cálculo de vectores: «Calculando… N de M fragmentos» con una barra, que se vuelve a pedir cada 2 s; «Listo» cuando no queda ninguno pendiente, y entonces deja de pedirse. Si el Proveedor falla, añade «Con problemas» con la causa y la ayuda del catálogo. Sin Proveedor activo, vacío. |
| `POST /settings/embeddings/check` | «Comprobar»: lista los modelos del Proveedor (`EmbeddingModels`) y devuelve el aviso (`#check-result`) y el paso «Modelo» rehecho (fuera de banda, `#model-choices`). Si responde, la lista pone arriba los modelos cuyo nombre contiene `embed` (sin distinguir mayúsculas) con «recomendado» en el modelo por defecto del catálogo (en Ollama, un nombre sin etiqueta y con `:latest` son el mismo modelo, y el ya elegido conserva su nombre), el resto plegado en «Otros modelos» y siempre «Otro…» para escribir el nombre (`model=__other` + `model_other`); el modelo marcado es el que se envía al guardar. Si responde sin ningún modelo de embeddings, dice cómo conseguir uno: el comando de la fila de presentación con el modelo recomendado (con botón de copiar; sin JavaScript sigue visible) o, sin comando, su enlace a los modelos. Si falla, muestra la causa con la ayuda del catálogo (el mismo texto que el estado, nunca el texto del error) y el paso «Modelo» ofrece las sugerencias del catálogo. Al abrir el detalle se pide sola si el Proveedor tiene dirección y, si exige clave, una guardada o una variable de entorno con valor. No guarda nada ni devuelve la clave; respeta la protección CSRF. |
| `GET /settings/librarian`, `GET /settings/librarian/<proveedor>` | Catálogo y detalle guiado del Bibliotecario, como los de embeddings: Ollama en «Recomendado»; OpenAI, «Otro compatible con OpenAI», GitHub Copilot y «Ninguno» en «Otras opciones»; un id desconocido da `404`. El vigente va destacado, sin marca de conexión. El detalle no tiene «Probar conexión». Si la dirección del Proveedor no es del propio equipo (`localhost`, una IP de bucle local o `0.0.0.0`), avisa de que se le enviarán trozos de los Documentos; en «Otro» sin dirección, lo avisa en condicional. |
| `POST /settings/librarian` | Guarda el Proveedor del Bibliotecario con los campos, la validación única (`422` junto a cada campo), la aplicación en caliente y el orden de escritura de `POST /settings/embeddings`. No cambia el Proveedor de embeddings ni recalcula vectores, y guardar los embeddings no cambia el Bibliotecario. Con `context=welcome` (paso 3), los `422` se pintan en la bienvenida y la tarjeta «Activado» ofrece «Ir a la biblioteca» y, si hay Proveedor, «Preguntar» (`/ask`). |
| `POST /settings/librarian/check` | «Comprobar», como el de embeddings, con los modelos para responder como principales: los que contienen `embed` quedan plegados en «Otros modelos», y siempre se puede escribir otro a mano. Solo se preselecciona el modelo ya elegido o el recomendado, si están en la lista. Actualiza además el aviso de privacidad. |
| `GET /settings/preview?row=&path=&include=&exclude=&name=` | Parcial que se pide al escribir una ruta: si existe, si es una carpeta y cuántos `.md` encontraría; si el nombre está vacío, lo propone (swap fuera de banda). |
| `POST /settings/pick-folder` | «Elegir carpeta…»: abre el selector de carpetas del sistema (macOS y Windows; en Linux no hay selector) y devuelve el parcial de la vista previa con la carpeta elegida (campo de ruta, validación y nombre propuesto si estaba vacío, como `/settings/preview`). Recibe `row`, `path`, `name`, `include` y `exclude`; el diálogo se abre en `path` si es una carpeta existente y, si no, en la carpeta personal. `404` sin selector disponible o si la petición no viene del bucle local; `403` con `Origin` ajeno. El botón solo se pinta en esos mismos casos. Cancelar el diálogo responde `204` y no cambia nada. Si el diálogo falla, el hueco de la validación muestra «No se pudo abrir el selector; escribe la ruta» (el detalle va solo al log). Solo hay un diálogo abierto a la vez en todo el servidor: otro clic muestra «Ya hay un selector abierto». Mientras está abierto, el botón se deshabilita y dice «Esperando al selector…»; si el navegador abandona la petición (cerrar o recargar la pestaña), el diálogo se cierra. |
| `POST /settings/librarian/character` | Elige el Personaje (`character`: `raven`, `mouse`, `owl`, `fox` o `turtle`) y lo recuerda en ese navegador con la cookie `sparck_character` (un año, `HttpOnly`, `SameSite=Lax`); sin cookie o con un valor desconocido es el cuervo. No toca `sparck.yaml`. Con htmx devuelve el selector y cambia el Personaje del botón flotante y de la cabecera del panel, sin tocar su Conversación; sin htmx redirige (`303`) a `/settings`. Un valor inválido da `422` y no cambia la cookie; respeta la protección CSRF. |
| `GET /ask`, `POST /ask` | «Bibliotecario», en el menú. Sin Proveedor del Bibliotecario, lo explica y enlaza a `/settings/librarian`. Con él, muestra el modelo y el Proveedor que responden, la pregunta y el filtro por Fuente (`question`, `source`), y avisa si no hay búsqueda por significado («puede encontrar menos»). `POST` devuelve la Respuesta completa (o «No lo encuentro») con sus Citas y los Fragmentos consultados; si el Proveedor falla, la Causa del fallo con su ayuda. Las preguntas y Respuestas anteriores quedan en la página, cada una con sus Citas y sus Fragmentos (que solo valen para ella); viajan en el formulario (`turn`) en cada pregunta. El formulario lleva además el número de la conversación guardada (`conversation`). Si la Respuesta se guarda, sin JavaScript `POST` redirige (`303`) a `/ask/<número>`, con `?source=` si se eligió una Fuente; si no, responde con la página. «Nueva conversación», y recargar `/ask`, empiezan una Conversación vacía. Funciona sin JavaScript. Con JavaScript, la Respuesta se ve mientras se escribe: `POST` con `Accept: application/x-ndjson` devuelve una línea por actualización (`result`, `notice`, `done`; la última, además, `conversation` con el número si hay conversación guardada), sin texto del modelo antes de la primera Cita válida. Al guardarse, la página toma la dirección de la conversación sin recargar; el panel no cambia la dirección. Mientras trabaja, la página lo anuncia (`role="status"`); «Parar», o salir de la página, cancela la petición al Proveedor, y «Parar» deja lo escrito marcado como interrumpido. Si el Proveedor falla a media Respuesta, se conserva lo escrito junto a la Causa del fallo. Cada pregunta ya contestada lleva su desenlace en `data-outcome`: `found`, `none`, `failed` o `interrupted`; mientras se escribe, ninguno. |
| `GET /ask/<número>` | Una conversación guardada: sus preguntas y Respuestas en orden, con sus Citas y Fragmentos consultados, y la caja para seguirla (`?source=` preselecciona la Fuente). Un número inexistente, o que no es un número, da `404`. |
| `GET /ask/panel` | Parcial con lo mismo que `/ask`, sin la página: el contenido del panel flotante. En todas las páginas menos `/ask`, un botón con el Personaje del Bibliotecario abre el panel para preguntar sin salir de la página. La Conversación del panel, y la Respuesta en curso, siguen al navegar, al ir atrás y al cerrar y abrir el panel; se vacían con «Nueva conversación» o al recargar. «Abrir en la página» lleva la Conversación a `/ask` (`POST` con la pregunta vacía, que solo la muestra). `Esc` lo cierra. En el móvil ocupa toda la pantalla y se cierra al abrir una Cita. Sin JavaScript, el botón es un enlace a `/ask`. El Personaje elegido se ve en ese botón, en la cabecera del panel y en la de `/ask`; es decorativo y los textos dicen «Bibliotecario». Su cara y su postura cuentan cómo va la pregunta: reposo sin pregunta en curso o al pulsar «Parar»; buscando desde el envío hasta que termina la Respuesta; encontrado si termina con Citas; sin respuesta si es «No lo encuentro», falla el Proveedor o se corta la conexión. Los dos desenlaces vuelven a reposo a los 4 s o con otra pregunta; si la Respuesta termina con el panel cerrado, el botón lo conserva hasta que se abre. Al elegir un Personaje en Ajustes, el del botón saluda algo más de un segundo. Con «reducir movimiento» cambian las caras, sin animación. |
| `GET /doc/<Fuente>/<ruta>` | El Documento renderizado (`DocRoute`); `#<ancla>` salta a un Fragmento. |
| `GET /search?q=&source=&type=&spec=` | Resultados de búsqueda (como mucho 50 pintados, más el total). |
| `GET /specs` | Las specs por id con sus artefactos. |
| `GET /status` | Parcial con el estado; se refresca solo cada 4 s. |
| `GET /static/...` | Recursos embebidos. |

- Tras guardar, la respuesta lleva `HX-Trigger: sparck:refresh-status` para que el indicador de estado se actualice al momento; los embeddings pendientes se ven avanzar ahí.
- Las tarjetas de Inicio (una por Fuente), Ajustes, la bienvenida y el detalle del Proveedor son un mismo componente: un `<details>` cuyo título es el `<summary>`, plegable también sin JavaScript. Salen abiertas salvo «Prepáralo» en el detalle de un Proveedor ya configurado. No se recuerda lo que se pliega a mano.
- Toda vista tiene su URL y funciona al recargar o compartir. Con la cabecera `HX-Request` se devuelve solo el fragmento de página.
- Un Documento inexistente o una ruta desconocida dan `404` con un mensaje claro; otros métodos distintos de GET/HEAD, `405`; un fallo interno, `500` sin detalles.
- El HTML crudo del Markdown no se sirve.
- **Protección frente a otras webs**: una petición con `Host` distinto de `server.addr` (o de `localhost`/`127.0.0.1`/`[::1]` con el mismo puerto) recibe `403` (DNS rebinding). Una petición que no es `GET`/`HEAD`/`OPTIONS` exige `Origin` (o, si falta, `Referer`) propio; sin él, o con uno ajeno, `403` (CSRF).
- Atajos: `/` o `Ctrl/Cmd+K` enfocan la búsqueda y `Esc` la suelta; en los resultados, `↓`/`↑` (desde la caja de búsqueda o fuera de un campo de texto) mueven la selección y `Enter` abre el resultado seleccionado. Modo claro y oscuro: sigue al sistema salvo que el usuario elija, y se recuerda.

### Búsqueda

- El texto completo no distingue mayúsculas ni tildes. Una consulta vacía no devuelve nada.
- Con Proveedor y vectores calculados se hace búsqueda híbrida (top 50 + top 50, RRF k = 60).
- **Sustituto**: si no hay Proveedor, no hay vectores, o el Proveedor falla o tarda más de 3 s, la búsqueda es solo de texto, **sin error**.
- Cada Documento aparece una vez, con su mejor Fragmento.

### Bibliotecario

- Recupera hasta 4 Fragmentos que contengan **alguna** de las palabras relevantes de la pregunta (y, con embeddings, los más parecidos), sin agrupar por Documento. La búsqueda normal sigue exigiendo todas.
- **Repreguntas** (Conversación): desde la segunda pregunta, antes de buscar, pide al modelo que la reescriba con las preguntas y Respuestas anteriores (como mucho las 4 últimas, recortadas), y busca y responde con el resultado. Si la reescritura falla o viene vacía, usa la pregunta tal cual. En la primera no hay llamada extra. La Conversación se guarda en el equipo (ver «Conversaciones guardadas») y no va al registro.
- Envía al Proveedor la pregunta y esos Fragmentos, marcados como datos; a Ollama le pide el tamaño de contexto. Sin Fragmentos no lo llama.
- Cada Cita enlaza al Ancla de su Fragmento. Sin ninguna válida, o si el modelo dice que no está, no hay Respuesta: «No lo encuentro». La Respuesta no lleva HTML, imágenes, diagramas ni enlaces que no sean Citas (ADR 0006).
- Generar no tiene tiempo máximo total: falla el Proveedor que calla 2 minutos.
- **GitHub Copilot** (ADR 0007): lo instala la persona e inicia sesión en él; Sparck lo busca en el `PATH` o en `COPILOT_CLI_PATH`, lo arranca en cada petición y lo cierra al acabar, sin herramientas ni acceso a archivos. No se arranca al abrir su detalle, solo con «Comprobar». Falta comprobarlo con una cuenta real.
- **Conversaciones guardadas** (ADR 0008): al terminar una Respuesta se guardan en `conversations.db`, junto al índice (permisos `0600` fuera de Windows), la pregunta como se escribió, el texto de la Respuesta, la fecha y, de cada Fragmento consultado, lo necesario para nombrarlo y enlazarlo, sin su texto. No se guardan «No lo encuentro», una pregunta ajena, una fallida ni una parada, ni nada de lo que el navegador envía como preguntas anteriores. La conversación se crea con su primera Respuesta; preguntar en una que ya no existe crea otra. Su número no se reutiliza. Si el archivo falla, se responde igual y el detalle va al registro.
- La sección `librarian` se aplica con `Reconfigure`, sin tocar los vectores.

### Embeddings

- Se calculan en segundo plano; ni indexar ni buscar los esperan.
- Solo se embeben los Fragmentos nuevos o modificados. Si cambia el modelo, se recalculan todos.
- Un Proveedor caído deja los Fragmentos pendientes y se muestra en el estado; se reintenta en el siguiente indexado.

## Niebla

Ideas aparcadas: no forman parte de ningún sistema en curso.

- **Bibliotecario, lo que falta** (preguntar con Ollama, OpenAI, compatibles y GitHub Copilot ya está en «Contratos»; la feature en curso es #42). Decidido en el grilling del 22 de diciembre de 2026:
  - **Orden**, una feature cada uno: (1) Ollama, OpenAI y compatibles con OpenAI; (2) GitHub Copilot, que funciona con la suscripción de la persona; (3) la API de Claude, con Adaptador propio y clave de API (Anthropic no permite usar la suscripción Pro/Max desde otras aplicaciones).
  - **Privacidad**: aviso al elegir un servicio externo, sin confirmar en cada pregunta.
  - **Modelo recomendado en Ollama**: `granite4.2:3b` (2,2 GB). Probado en un M1 de 8 GB con documentos de Sparck: rechazó las 6 preguntas ajenas y tardó unos 15 s de media por respuesta; `qwen3.5:4b` redacta mejor, pero tardó entre 34 y 127 s.
- **Copilot para embeddings**: no se ha encontrado API pública; solo un endpoint no documentado (`api.githubcopilot.com/embeddings`) con intercambio de token. Aparcado hasta que la haya.
- **Suscripción de ChatGPT para el Bibliotecario**: «Sign in with ChatGPT» está en vista previa limitada a aplicaciones asociadas. Aparcado hasta que se abra a cualquier aplicación.

## Objetivos de rendimiento

- Indexar ~1.000 Documentos sin embeddings en menos de 10 s.
- Reindexar sin cambios en menos de 1 s.
- Compila para Windows, macOS y Linux sin cgo.

## Límites conocidos

- Un Documento modificado vuelve a embeber todos sus Fragmentos.
- Con semántica activa, una consulta casi siempre devuelve algo: no hay umbral de similitud configurable.
- Cada búsqueda semántica lee todos los vectores del modelo (suficiente para unos 10.000 Fragmentos).
- Un Proveedor lento retrasa cada búsqueda hasta 3 s.
- Los enlaces solo se resuelven dentro de la misma Fuente.
