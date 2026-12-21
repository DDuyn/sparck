# 01: Validar y aplicar la configuración antes de escribirla

**What to build:** Guardar desde `/settings` (Proveedor y Fuentes) nunca deja en disco una configuración que Sparck no puede abrir. Hoy `embeddingsSave` (`internal/web/embeddings.go:186-216`) escribe la clave, luego el YAML y luego llama a `Reconfigure`. Si `Reconfigure` falla, el YAML ya está escrito y en el siguiente arranque `Open` falla. La validez de los embeddings está repartida entre `web.validate` (`:163-184`), `Config.Validate` (`internal/config/config.go:208`, que solo comprueba `batch_size`) y la construcción del Proveedor (`internal/library/credentials.go:26-47`, `embedding.New`). Las Fuentes siguen el mismo orden (`internal/web/settings.go:144-164`).

**Origen:** retro, hallazgo 1 (alta). Contrato de `PRODUCT.md` («valida antes de escribir nada») y ADR 0005 («la fachada valida y delega»).

**Blocked by:** —

**Status:** ready-for-agent

- [ ] Las reglas de validez de la configuración de embeddings (clave de `api_key_ref` presente, variable de `api_key_env` con valor cuando no hay otra clave, modelo y endpoint obligatorios según el adaptador) se comprueban en un único sitio, detrás de la fachada, antes de escribir nada.
- [ ] Si aplicar la configuración falla, el archivo no cambia y la respuesta es un error claro (no un 500 genérico).
- [ ] Test HTTP que reproduce el caso: opción `other` con `api_key_env` apuntando a una variable vacía y sin clave tecleada → no se escribe el YAML y el siguiente `Open` del archivo funciona.
- [ ] El mismo orden (validar y aplicar antes de escribir) vale para las Fuentes.
- [ ] La web deja de reimplementar las reglas que pasan a la fachada.
- [ ] `PRODUCT.md` refleja el comportamiento si cambia algún código de respuesta.
