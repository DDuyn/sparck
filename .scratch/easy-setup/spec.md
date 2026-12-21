# Spec: Uso sin conocimientos técnicos — instalación y configuración desde la interfaz

Status: retro-pending

Origen: `.scratch/backlog.md` (punto 1). Parte del MVP (`.scratch/mvp-index/spec.md`).

## Problem Statement

Hoy, para usar Sparck hay que clonar el repositorio, tener Go, compilar, copiar `sparck.example.yaml` a `sparck.yaml`, editarlo a mano y arrancar desde la terminal. Si falta el archivo, la aplicación no arranca (`error: config: open sparck.yaml: no such file or directory`). Los compañeros de equipo que no programan en Go, o que no se manejan en la terminal, no pueden pasar de ahí.

Configurar la búsqueda semántica es aún más difícil: hay que conocer el endpoint del Proveedor, el nombre del modelo y crear una variable de entorno con la clave. Además, quien tiene GitHub Copilot Business no sabe que puede usar GitHub Models con su propia cuenta para los embeddings.

## Solution

Sparck se reparte como un ejecutable descargable desde una GitHub Release. Al hacer doble clic, el ejecutable arranca el servidor y abre el navegador. Si no hay configuración, muestra una pantalla de bienvenida para añadir la primera Fuente. Desde la interfaz se gestionan las Fuentes y el Proveedor de embeddings, con opciones preparadas para GitHub Models (recomendada para quien tiene Copilot), OpenAI, Ollama y cualquier API compatible con OpenAI. Los cambios se guardan en el `sparck.yaml` de una carpeta por usuario y se aplican sin reiniciar.

El YAML sigue existiendo y se puede editar a mano: la interfaz es otra forma de escribirlo, no lo sustituye.

## User Stories

### Instalación y arranque
1. Como compañero sin Go, quiero descargar un único archivo para mi sistema (Windows, macOS o Linux; amd64 o arm64) desde una página de Releases, para no instalar nada más.
2. Como compañero, quiero arrancar Sparck con doble clic, sin escribir ningún comando, para usarlo como cualquier aplicación.
3. Como compañero, quiero que al arrancar se abra el navegador en Sparck, para no tener que saber la dirección.
4. Como desarrollador, quiero `sparck serve -no-open`, para arrancar sin abrir el navegador (por ejemplo, desde scripts).
5. Como compañero, quiero que, si Sparck ya está abierto en ese puerto, un segundo doble clic abra el navegador en esa instancia en lugar de fallar, para no ver errores al repetir el gesto.
6. Como compañero en macOS, quiero instrucciones claras en el README para abrir un ejecutable sin firmar la primera vez, para no quedarme bloqueado por el aviso de seguridad.

### Configuración por usuario
7. Como compañero, quiero que Sparck arranque aunque no exista ningún archivo de configuración, para empezar sin preparar nada.
8. Como compañero, quiero que la configuración y el índice se guarden en una carpeta por usuario (`os.UserConfigDir()/sparck`: `~/.config/sparck/` en Linux, `~/Library/Application Support/sparck/` en macOS, `%AppData%\sparck` en Windows), para no perderlos al mover o actualizar el ejecutable.
9. Como desarrollador, quiero que `-config ruta` siga funcionando y que un `sparck.yaml` en la carpeta actual tenga prioridad sobre la carpeta de usuario, para seguir trabajando como hasta ahora en el repositorio.
10. Como compañero, quiero ver en la interfaz qué archivo de configuración se está usando, para encontrarlo si quiero editarlo a mano.

### Bienvenida y Fuentes
11. Como compañero que abre Sparck por primera vez, quiero una pantalla de bienvenida que me pida la carpeta de mi proyecto, para tener algo que leer en un minuto.
12. Como compañero, quiero añadir una Fuente escribiendo o pegando la ruta de una carpeta y viendo al momento si existe y cuántos `.md` contiene, para saber si he acertado antes de guardar.
13. Como compañero, quiero que el nombre de la Fuente se proponga a partir del nombre de la carpeta, para no tener que inventarlo.
14. Como compañero, quiero editar y quitar Fuentes, incluidos sus `include`/`exclude`, para ajustar qué se indexa.
15. Como compañero, quiero mensajes de error claros y en castellano (ruta inexistente, nombre repetido o con `/`), junto al campo que falla, para corregirlo sin adivinar.
16. Como compañero, quiero que al guardar se reindexe y se vigilen las carpetas nuevas sin reiniciar, y que los Documentos de una Fuente quitada desaparezcan del índice, para ver el resultado al instante.

### Proveedor de embeddings
17. Como compañero, quiero elegir el Proveedor de una lista de opciones preparadas (Ninguno, GitHub Models, OpenAI, Ollama, Otro compatible con OpenAI) que rellenan el endpoint y solo me piden lo necesario, para no conocer los detalles de cada API.
18. Como compañero con GitHub Copilot Business, quiero que la opción GitHub Models me explique cómo crear un token con `models:read` (con enlace directo a GitHub), para usar los embeddings incluidos en mi cuenta.
19. Como compañero, quiero pegar una clave de API en la interfaz, o indicar una variable de entorno, para usar OpenAI, GitHub Models u otros servicios.
20. Como compañero, quiero un botón «Probar conexión» que diga si el Proveedor responde y el modelo existe, para saber si la búsqueda semántica va a funcionar.
21. Como compañero, quiero elegir el modelo de una lista con los que ofrece el Proveedor (cuando la API lo permita), para no escribir nombres a mano.
22. Como compañero, quiero que al cambiar de Proveedor o de modelo los vectores se recalculen en segundo plano mientras la búsqueda por texto sigue funcionando, para no esperar.
23. Como compañero, quiero que las claves y tokens nunca se guarden en `sparck.yaml` ni se muestren completos en la interfaz, para poder compartir mi configuración sin filtrar secretos.

### Seguridad
24. Como compañero, quiero que ninguna web que visite pueda cambiar mi configuración de Sparck por detrás, para no exponer mis carpetas ni mis credenciales.

## Implementation Decisions

- **Release**: un workflow de GitHub Actions que se dispara con un tag `v*`, compila sin cgo para linux/darwin/windows × amd64/arm64, empaqueta (`.zip` en Windows, `.tar.gz` en el resto) y publica los archivos y sus sumas SHA-256 en una GitHub Release. La versión se inyecta en el binario y se muestra en la interfaz. Sin firma de código por ahora.
- **CLI**: sin subcomando, `sparck` equivale a `sparck serve` (necesario para el doble clic). `serve` abre el navegador salvo con `-no-open`. Si la dirección está ocupada por otra instancia de Sparck (se comprueba con una petición a `/status`), abre el navegador en ella y termina; si la ocupa otro programa, falla con un mensaje claro. `index` y `search` sin Fuentes configuradas terminan con un mensaje que remite a `sparck serve`.
- **Resolución de la configuración**, en este orden: `-config ruta`; `sparck.yaml` en la carpeta actual; `sparck.yaml` en la carpeta de usuario (`os.UserConfigDir()/sparck`). Si no existe ninguno, se usan los valores por defecto y el archivo se crea en la carpeta de usuario al primer guardado. Rutas relativas e índice siguen resolviéndose respecto al archivo de configuración.
- **Validación**: cero Fuentes deja de ser un error. El resto de reglas se mantiene, pero los errores pasan a estar asociados a un campo para mostrarlos en el formulario.
- **Escritura del YAML**: la configuración se serializa entera y se escribe de forma atómica (archivo temporal + renombrar). Los comentarios de un archivo escrito a mano se pierden al guardar desde la interfaz; la interfaz lo avisa si detecta comentarios.
- **Secretos**: se guardan en `credentials.json` en la carpeta de usuario, con permisos `0600`, referenciados desde el YAML por nombre (`api_key_ref`). `api_key_env` sigue funcionando y tiene prioridad. La interfaz muestra solo los últimos caracteres.
- **Aplicar sin reiniciar**: la fachada gana una operación `Reconfigure(cfg)` que valida, cambia las Fuentes y el Proveedor, borra del índice los Documentos de Fuentes quitadas, reinicia el vigilante de cambios y lanza un indexado. Se serializa con los indexados en curso, igual que `Index`. La orquestación vive en `internal/indexer` (ADR 0002); la fachada solo delega.
- **Proveedores**: se mantiene la interfaz `Embedder`. Las opciones preparadas son configuraciones de los adaptadores que ya existen: `openai` (GitHub Models, OpenAI, Otro) y `ollama`. No se usa la API interna de la suscripción de Copilot: no está documentada para terceros. Para los embeddings, quien tiene Copilot usa **GitHub Models** (API oficial, acceso gratuito con límites en cualquier cuenta, más altos con Copilot Business; token con `models:read`). El chat con la suscripción de Copilot irá por el **Copilot SDK** oficial, en la configuración del modelo de chat (punto 2 del backlog). Cada adaptador puede ofrecer, además, «probar conexión» y «listar modelos»; si no los ofrece, la interfaz no muestra esos controles.
- **Seguridad de la web**: el servidor sigue escuchando solo en `127.0.0.1` por defecto. Toda petición que modifica algo (POST) exige que `Origin`/`Host` coincidan con la dirección del servidor, para evitar CSRF desde otras webs y ataques de DNS rebinding.
- **Interfaz**: nuevas rutas `/settings` (Fuentes y Proveedor) y `/welcome` (se redirige a ella desde `/` si no hay Fuentes). Formularios con htmx: validación de la ruta al escribir y prueba de conexión.
- **Documentación**: nuevo ADR 0005 («la configuración se edita también desde la interfaz y vive en la carpeta de usuario»); `PRODUCT.md` (contratos de configuración, CLI y web) y README (instalación desde Releases, primer arranque, aviso de macOS) actualizados; `GLOSSARY.md` si aparece vocabulario nuevo.

## Testing Decisions

- **TDD obligatorio** por ticket, en las costuras acordadas.
- **Fachada** (`tests/`): `Open` con cero Fuentes; `Reconfigure` añadiendo y quitando Fuentes (los Documentos aparecen y desaparecen), cambiando de Proveedor o modelo (los vectores se invalidan) y con configuración inválida (no cambia nada); el vigilante sigue las Fuentes nuevas. Resolución de la configuración y escritura atómica del YAML a través del cargador público, con carpetas temporales en lugar de la carpeta de usuario real.
- **HTTP** (`httptest`): bienvenida sin Fuentes; validación de ruta (existe, recuento de `.md`); guardar Fuentes y Proveedor; errores por campo; rechazo de POST con `Origin` ajeno; los secretos no aparecen en ninguna respuesta.
- **Adaptadores**: «probar conexión» y «listar modelos» contra un `httptest.Server`. Ninguna prueba sale a la red.
- **CLI**: la apertura del navegador se inyecta (función sustituible) para comprobar que se llama o no según `-no-open`, sin abrir nada en los tests.
- **Release**: se comprueba ejecutando el workflow con un tag de prueba, no en la suite.

## Out of Scope

- Configurar el modelo de chat (incluido el Copilot SDK) y la bibliotecaria (puntos 2 y 5 del backlog).
- Usar la API interna de la suscripción de Copilot (sustituida por GitHub Models y el Copilot SDK, ambos oficiales).
- Editar desde la interfaz las reglas de Clasificación, `server.addr` o `index.path` (siguen en el YAML).
- Selector nativo de carpetas: un navegador no entrega la ruta completa; se escribe o se pega.
- Firma y notarización del ejecutable, instaladores (`.msi`, `.dmg`), Homebrew.
- Actualizaciones automáticas.
- Versión web pura en GitHub Pages.
- Servidor compartido, autenticación de usuarios.

## Preguntas abiertas

- **GitHub Models con Copilot Business**: confirmar en la documentación oficial los límites de uso de los modelos de embeddings. Se resuelve al probar el ticket 06; no bloquea nada.

## Comments

### Retro de la feature (2026-12-21)

**Resumen.** Siete tickets hechos (01–07) y uno descartado (08, la API interna de Copilot, sustituida antes de empezar por GitHub Models y el Copilot SDK en `4ae789e`). Son 37 commits entre `effcb1f` y `5959042`: los tickets 01–06 se hicieron el 2026-12-18 entre las 19:37 y las 20:55, y el 07 el 2026-12-21. El diff es de 89 archivos, +4450/−202. La release `v0.0.1-alpha` está publicada y comprobada, y la CI de `main` está en verde. Se cubren 20 de las 24 historias de usuario; las otras 4 quedan a medias (ver más abajo). **Coste**: no hay, porque ningún ticket anota `coste:`.

#### Hallazgos, de mayor a menor gravedad

**Alta**

1. **Guardar el Proveedor escribe el YAML antes de aplicarlo, y la validación está repartida en tres sitios** (audit, spec). `internal/web/embeddings.go:186-216` llama a `SaveCredential`, luego a `SaveConfig` y luego a `Reconfigure`. La validación está en tres sitios: la web la reimplementa en parte (`validate`, `:163-184`), `Config.Validate` (`internal/config/config.go:208`) solo comprueba `batch_size`, y el resto (clave de `api_key_ref`, variable de `api_key_env` vacía) se descubre al construir el Proveedor (`internal/library/credentials.go:26-47`, `embedding.New`). Si `Reconfigure` falla, queda en disco un YAML con el que `Open` no arranca. Eso rompe el objetivo de la feature, que es arrancar siempre con un doble clic. También contradice el contrato de `PRODUCT.md` («valida antes de escribir nada») y el ADR 0005 («la fachada valida y delega»). El ticket 06 lo deja anotado como aceptado («Guardar no es transaccional»). Las Fuentes siguen el mismo patrón (`internal/web/settings.go:144-164`). El caso concreto de la auditoría (opción `other`, `api_key_env` sin valor) es plausible pero no está reproducido.
2. **`/status` puede mostrar la clave** (spec, historia 23). El último error del Proveedor se muestra tal cual (`internal/library/status.go:55`, `internal/web/templates/status.html:7`) e incluye hasta 512 bytes del cuerpo de la respuesta (`internal/embedding/http.go:80`). «Probar conexión» ya no lo hace desde `d15fc0f`, pero `/status` sí. Está anotado en el ticket 06 y no tiene ticket.

**Media**

3. **La fachada orquesta el cambio en caliente** (audit, ADR 0002 §1 y ADR 0005). La decisión de si cambió el Proveedor (`credGen`/`appliedGen`) y el reapuntado de los vigilantes viven en la fachada: `internal/library/library.go:127-133`, `:358-377` e `internal/library/watch.go:61-130` (commits `854ffba`, `2070753`, `b46e9b0`, `8b3769a`). La review del 04 movió el cambio de cola a `indexer.Embeddings`, pero el «cuándo» se quedó en la fachada, así que ningún módulo es dueño de «aplicar una configuración».
4. **La web duplica conocimiento del adaptador `embedding`** (audit). Los endpoints por defecto están repetidos en `internal/web/embeddings.go:18-75` frente a `internal/embedding/http.go:15-16`. `presetOf` deduce la opción a partir del host, y la web vuelve a calcular la prioridad `api_key_env` > clave tecleada > `api_key_ref`, que ya vive en `embeddingSettings`. Para que la web lo consiga, la fachada exporta utilidades superficiales (`GitHubModelsEndpoint`, `IsGitHubModels`, y `SaveCredential`, `CredentialHint` y `HasCredential` por separado). Cambiar un endpoint o el orden de resolución obliga a tocar tres paquetes.
5. **Documentación desalineada** (spec):
   - `PRODUCT.md:52` dice que `credentials.json` va en `~/.config/sparck/` en macOS, pero el código usa `os.UserConfigDir()` (`~/Library/Application Support/sparck`, `internal/config/credentials.go:19`). La historia 8 de esta spec repite el error.
   - El ADR 0005 habla de la interfaz en futuro y no recoge `credentials.json` ni `api_key_ref`.
6. **Test intermitente `SQLITE_BUSY`** (proceso). Falla en `Index` mientras la cola de embeddings escribe, en torno a 1 de cada 20 ejecuciones. Está anotado en el ticket 06 («previo a este ticket», ya en `0fa49ae`) y no tiene ticket ni entrada en el backlog. Con `go test -race` en el hook `pre-push` y en la CI, tarde o temprano parará la línea o hará que se reintente sin mirar.
7. **Revisión opcional a criterio de quien implementa** (proceso). Se revisaron el 04 y el 06, y ambas reviews encontraron fallos reales: una carrera entre `Watch` y `Reconfigure`, una clave que se filtraba en el texto del error, y el token de GitHub enviado a OpenAI. El 01, 02, 03, 05 y 07 no se revisaron. El 03, que es protección de peticiones (Host y CSRF), es seguridad y no tiene ni sección de comentarios. Los hallazgos 1 y 4 nacen en el 05 y el 06.

**Baja**

8. **Seam de tests de la CLI sin registrar** (audit). `cmd/sparck/main_test.go` y `serve_test.go`, con un `env` inyectable (`cmd/sparck/main.go:31-45`), no están en `AGENTS.md`, ni en el ADR 0001 §4, ni en `docs/ARCHITECTURE.md`. Solo los justifica el ticket 01.
9. **`internal/version` se importa desde `web` y `cmd`** (`internal/web/web.go:24`, `cmd/sparck/main.go:20`; commit `edcaabf`). Esto se salta la regla de dependencias del ADR 0001 §2 y del ADR 0002 §4 sin dejarlo anotado.
10. **Historias a medias** (spec):
    - 15: un solo error por envío.
    - 21: GitHub Models ofrece un `datalist` fijo, aunque tiene `/catalog/models`.
    - 16: guardar las Fuentes espera al indexado de texto, que es síncrono.
11. **Riesgos de errores del Proveedor sin ticket** (spec, ticket 06):
    - Un 403 por límite de uso se muestra como «clave rechazada», y un 429 cae en el error genérico.
    - La pregunta abierta sobre los límites de GitHub Models con Copilot Business sigue sin responder.
12. **Fuera de la spec, todo documentado**: `sparck -version`, la cabecera `X-Sparck`, una credencial por opción, `SaveConfig` conserva los permisos, `WithEmbedder` en `Reconfigure`, y la bienvenida añade en vez de reemplazar.
13. **Contratos de `PRODUCT.md` que cambiaron dos veces**, sin problema:
    - La fila de la CLI (`5ed6fec`, `8c860a3`) y `GET /` (aviso provisional en el 01, redirección en el 05) cambiaron de forma incremental y prevista.
    - `POST /settings/embeddings` cambió en `3d20441` y otra vez en `6594654` por la review.
    - El Sustituto (búsqueda solo de texto) no cambió.
14. **Trazabilidad de sesiones** (proceso). De `~/.claude/projects` solo queda una sesión, posterior al 07; las de 01–06 no se conservan, y ningún ticket anota `session_id` ni coste. Por eso las categorías de navegación y de economía de herramientas no se pueden evaluar. Las barreras automáticas sí están: `scripts/check.sh` (gofmt, vet, `go test -race`) corre en el `pre-push` y en la CI, y la CI compila para 6 plataformas. No hay linter estático (staticcheck o golangci-lint).

#### Para Ariadna

- `thread`, `retro` y `audit` dan por hecho que hay issues de GitHub (`gh`, sub-issues, labels, `retro-pending`). Este repo usa el tracker local de `docs/agents/issue-tracker.md` (`.scratch/<feature>/`, una línea `Status:`, `## Comments`). Por eso `thread` devolvió una frontera vacía con la feature terminada, y la retro tuvo que improvisar dónde dejar el documento y cómo marcar `retro-pending`. Habría que leer `docs/agents/issue-tracker.md` y aplicar su variante local: commits `#NN`, la spec como cuerpo de la feature, y el cierre como comentario más `Status:`.
- En modo manual con el tracker local no hay dónde registrar el `session_id` ni el coste, y las sesiones caducan. El paso de cierre de `ticket` podría dejarlos en `## Comments`.

**Seguimiento (2026-12-21).** Los hallazgos 1–11 son ahora la feature #2 en GitHub, con los tickets #3–#14 (Sparck pasó al flujo de Ariadna sobre GitHub). Los hallazgos 12 y 13 son informativos, y el 14 y «Para Ariadna» se resuelven en el plugin.
