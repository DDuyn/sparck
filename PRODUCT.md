# Producto

Sparck es una biblioteca local de documentación Markdown. Reúne en una sola aplicación web, que cada persona ejecuta en su máquina, los Documentos de una o varias Fuentes. Los clasifica por Tipo y ofrece lectura cómoda y búsqueda híbrida: texto completo siempre y, opcionalmente, semántica. Es un único binario Go con SQLite y htmx, sin servicios que levantar. Vocabulario en [GLOSSARY.md](GLOSSARY.md). El nombre homenajea a Karen Spärck Jones (ver [README](README.md#por-qué-sparck)).

## Para quién

Equipos que trabajan con flujos spec-driven (speckit y similares) y agentes, y que acumulan cientos o miles de `.md`: specs, planes, tareas, la constitución, skills, ADRs, tickets… Necesitan ver qué es cada cosa y encontrar lo que habla de un tema aunque no usen las mismas palabras.

## Qué hace

- **Indexa** las Fuentes de `sparck.yaml` respetando `include`/`exclude`. Clasifica cada Documento por Tipo y extrae su id de spec, su Título, su frontmatter, sus Fragmentos y sus enlaces.
- **Reindexa** de forma incremental (por hash) y, con `serve`, en caliente cuando cambian archivos.
- **Lee**: árbol de navegación, Markdown renderizado (tablas, listas de tareas, código resaltado, mermaid), índice de contenidos, backlinks, metadatos y frontmatter, página de specs e inicio con contadores por Tipo y recientes.
- **Busca** en vivo, con resultados agrupados por Documento, snippet resaltado y salto a la sección. Se puede filtrar por Fuente, Tipo e id de spec.
- **Muestra el estado**: Documentos, Fragmentos, embeddings embebidos y pendientes, y el último error del Proveedor.

## Contratos

Lo que otros (personas, scripts, enlaces guardados) pueden dar por fijo. Cambiar algo de esta sección es un cambio de producto y se refleja aquí.

### CLI

| Comando | Efecto | Salida |
|---------|--------|--------|
| `sparck [-config sparck.yaml] [serve [-no-open]]` | Sin subcomando equivale a `serve`. Indexa, vigila las Fuentes y sirve la web en `server.addr` hasta Ctrl+C. | Informe de indexado y la URL. |
| `sparck index` | Indexa y espera a los embeddings pendientes, si hay Proveedor. | `añadidos N, modificados N, borrados N, sin cambios N`; avisos por stderr. |
| `sparck search [-source F] [-type T] [-spec ID] <consulta>` | Busca en el índice. | Una línea por resultado: puntuación, `[Tipo] Título (Fuente:ruta#ancla)`, breadcrumb y snippet con las coincidencias entre corchetes. |

- Código de salida: `0` si va bien, `1` si hay un error (configuración, índice, búsqueda), `2` si el uso es incorrecto (comando desconocido, falta la consulta).
- La configuración se busca en este orden: `-config ruta`; `sparck.yaml` en la carpeta actual; `sparck.yaml` en la carpeta de usuario (`os.UserConfigDir()/sparck`: `~/.config/sparck/` en Linux, `~/Library/Application Support/sparck/` en macOS, `%AppData%\sparck` en Windows). Si no existe ninguno, se usan los valores por defecto con cero Fuentes y el índice va a la carpeta de usuario.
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
| `embeddings.api_key_env` | — | **Nombre** de la variable de entorno con la clave; la clave nunca va en el YAML. |
| `embeddings.batch_size` | `32` | Fragmentos por petición al Proveedor. |

Una configuración inválida hace fallar el arranque con un mensaje que nombra el campo.

**Aplicar cambios sin reiniciar.** La fachada ofrece `Reconfigure(cfg)`: valida la configuración nueva y, si es válida, la aplica con la aplicación en marcha; si no, devuelve el error y no cambia nada. Cambia las Fuentes y las reglas de Clasificación y reindexa, de modo que los Documentos (y sus Fragmentos, vectores y enlaces) de una Fuente quitada desaparecen del índice y los de una nueva aparecen en la búsqueda. Si cambia el Proveedor de embeddings o su modelo, los vectores del modelo anterior se invalidan y se recalculan en segundo plano; la búsqueda por texto sigue funcionando mientras tanto. El vigilante de cambios pasa a seguir las Fuentes nuevas y deja las quitadas. `server.addr` e `index.path` no se aplican en caliente.

**Guardar.** La configuración se escribe entera de forma atómica (archivo temporal y renombrado) y se crea la carpeta si no existe; volver a cargar el archivo da la misma configuración. Los comentarios de un archivo escrito a mano se pierden al guardar: la fachada permite saber de antemano si el archivo los tiene.

### Web

| Ruta | Contenido |
|------|-----------|
| `GET /` | Inicio: Fuentes con contadores por Tipo y Documentos recientes. Sin Fuentes redirige (`303`) a `/welcome`. |
| `GET /welcome`, `POST /welcome` | Bienvenida: pide la carpeta del proyecto (el nombre se propone a partir de ella). Al guardar, escribe la configuración, la aplica con `Reconfigure` y redirige a `/`. Con Fuentes ya configuradas, `GET` redirige a `/`. |
| `GET /settings`, `POST /settings` | Ajustes: muestra el archivo de configuración en uso (y avisa si tiene comentarios, que se perderían al guardar) y permite ver, añadir, editar (`include`/`exclude`) y quitar Fuentes. Campos repetidos por fila (`name`, `path`, `include`, `exclude`); `action=add` añade una fila vacía sin guardar, `remove=<fila>` quita esa fila y guarda. Los errores de validación salen en castellano junto al campo (`422`); nada se escribe si hay alguno. Las rutas se guardan absolutas. |
| `GET /settings/preview?row=&path=&include=&exclude=&name=` | Parcial que se pide al escribir una ruta: si existe, si es una carpeta y cuántos `.md` encontraría; si el nombre está vacío, lo propone (swap fuera de banda). |
| `GET /doc/<Fuente>/<ruta>` | El Documento renderizado (`DocRoute`); `#<ancla>` salta a un Fragmento. |
| `GET /search?q=&source=&type=&spec=` | Resultados de búsqueda (como mucho 50 pintados, más el total). |
| `GET /specs` | Las specs por id con sus artefactos. |
| `GET /status` | Parcial con el estado; se refresca solo cada 4 s. |
| `GET /static/...` | Recursos embebidos. |

- Tras guardar, la respuesta lleva `HX-Trigger: sparck:refresh-status` para que el indicador de estado se actualice al momento; los embeddings pendientes se ven avanzar ahí.
- Toda vista tiene su URL y funciona al recargar o compartir. Con la cabecera `HX-Request` se devuelve solo el fragmento de página.
- Un Documento inexistente o una ruta desconocida dan `404` con un mensaje claro; otros métodos distintos de GET/HEAD, `405`; un fallo interno, `500` sin detalles.
- El HTML crudo del Markdown no se sirve.
- **Protección frente a otras webs**: una petición con `Host` distinto de `server.addr` (o de `localhost`/`127.0.0.1`/`[::1]` con el mismo puerto) recibe `403` (DNS rebinding). Una petición que no es `GET`/`HEAD`/`OPTIONS` exige `Origin` (o, si falta, `Referer`) propio; sin él, o con uno ajeno, `403` (CSRF).
- Atajos: `/` o `Ctrl/Cmd+K` enfocan la búsqueda y `Esc` la suelta. Modo claro y oscuro.

### Búsqueda

- El texto completo no distingue mayúsculas ni tildes. Una consulta vacía no devuelve nada.
- Con Proveedor y vectores calculados se hace búsqueda híbrida (top 50 + top 50, RRF k = 60).
- **Sustituto**: si no hay Proveedor, no hay vectores, o el Proveedor falla o tarda más de 3 s, la búsqueda es solo de texto, **sin error**.
- Cada Documento aparece una vez, con su mejor Fragmento.

### Embeddings

- Se calculan en segundo plano; ni indexar ni buscar los esperan.
- Solo se embeben los Fragmentos nuevos o modificados. Si cambia el modelo, se recalculan todos.
- Un Proveedor caído deja los Fragmentos pendientes y se muestra en el estado; se reintenta en el siguiente indexado.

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
