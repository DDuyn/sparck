# ADR 0005: La configuración vive en la carpeta de usuario y se edita también desde la interfaz

Estado: aceptado.

## Contexto

Para usar Sparck había que copiar `sparck.example.yaml` a `sparck.yaml`, editarlo a mano y arrancar desde la terminal; sin el archivo, la aplicación no arrancaba. Eso deja fuera a quien no programa. El objetivo (spec `easy-setup`) es que baste un doble clic y configurar desde el navegador.

## Decisión

- La configuración se busca en este orden: `-config ruta`, `sparck.yaml` en la carpeta actual y `sparck.yaml` en la carpeta de usuario (`os.UserConfigDir()/sparck`). Sin ninguno, se usan los valores por defecto con cero Fuentes y el archivo se crea en la carpeta de usuario al primer guardado; el índice va también allí.
- Cero Fuentes deja de ser un error de validación. `index` y `search` sin Fuentes fallan con un mensaje que remite a `sparck serve`; `serve` arranca y la web lo avisa.
- El YAML sigue existiendo y se puede editar a mano. La interfaz es otra forma de escribirlo, no lo sustituye. Un `sparck.yaml` en la carpeta actual tiene prioridad sobre el de usuario, para seguir trabajando en un repositorio como hasta ahora.
- El cargador público (`library.FindConfig`) devuelve qué archivo usa y si existe, y recibe la carpeta actual y la de usuario por parámetro para poder probarlo sin tocar las reales.
- Los secretos nunca van en el YAML. El YAML guarda `api_key_env` (nombre de una variable de entorno) y/o `api_key_ref` (nombre de una clave de `credentials.json`). `credentials.json` vive junto al YAML, en la carpeta de usuario (`os.UserConfigDir()/sparck`: `~/.config/sparck/` en Linux, `~/Library/Application Support/sparck/` en macOS, `%AppData%\sparck` en Windows), con permisos 0600 y escritura atómica (archivo temporal y renombrado). Es lo que escribe la interfaz al pegar una clave.
- Prioridad de la clave: si `api_key_env` apunta a una variable con valor, gana sobre `api_key_ref`; si no, se usa `api_key_ref`, y si la clave no existe en `credentials.json` la configuración es inválida.
- `Library.Reconfigure(cfg)` aplica una configuración nueva sin reiniciar, y `library.SaveConfig` la escribe de forma atómica (ver `PRODUCT.md`). La orquestación del cambio vive en `internal/indexer` (ADR 0002); la fachada solo valida, construye el Proveedor y delega.

## Consecuencias

- Al guardar desde la interfaz se perderán los comentarios de un YAML escrito a mano (se avisará).
- Las rutas relativas y el índice siguen resolviéndose respecto al archivo de configuración.
