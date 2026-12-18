# Spec: Uso sin conocimientos técnicos — instalación y configuración desde la interfaz

Status: ready-for-agent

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
8. Como compañero, quiero que la configuración y el índice se guarden en una carpeta por usuario (`~/.config/sparck/` en macOS y Linux, `%AppData%\sparck` en Windows), para no perderlos al mover o actualizar el ejecutable.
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
18. Como compañero con GitHub Copilot Business, quiero que la opción GitHub Models me explique cómo crear un token con `models:read` (con enlace directo a GitHub), para usar los embeddings incluidos en mi cuenta sin pedir nada a la empresa.
19. Como compañero, quiero pegar una clave de API en la interfaz, o indicar una variable de entorno, para usar OpenAI, GitHub Models u otros servicios.
20. Como compañero, quiero un botón «Probar conexión» que diga si el Proveedor responde y el modelo existe, para saber si la búsqueda semántica va a funcionar.
21. Como compañero, quiero elegir el modelo de una lista con los que ofrece el Proveedor (cuando la API lo permita), para no escribir nombres a mano.
22. Como compañero, quiero que al cambiar de Proveedor o de modelo los vectores se recalculen en segundo plano mientras la búsqueda por texto sigue funcionando, para no esperar.
23. Como compañero, quiero que las claves y tokens nunca se guarden en `sparck.yaml` ni se muestren completos en la interfaz, para poder compartir mi configuración sin filtrar secretos.

### Seguridad
24. Como compañero, quiero que ninguna web que visite pueda cambiar mi configuración de Sparck por detrás, para no exponer mis carpetas ni mis credenciales.

## Implementation Decisions

- **Release**: un workflow de GitHub Actions que se dispara con un tag `v*`, compila sin cgo para linux/darwin/windows × amd64/arm64, empaqueta (`.zip` en Windows, `.tar.gz` en el resto) y publica los archivos y sus sumas SHA-256 en una GitHub Release. La versión se inyecta en el binario y se muestra en la interfaz. Antes de la primera Release se renombra el repositorio a `sparck` para que coincida con el módulo Go. Sin firma de código por ahora.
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

- **GitHub Models con Copilot Business**: confirmar en la documentación oficial los límites de uso de los modelos de embeddings y si el token de una cuenta de empresa necesita que la organización tenga Models activado. Se resuelve al probar el ticket 06; no bloquea nada.
