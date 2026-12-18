# 08: Proveedor GitHub Copilot (suscripción)

**Status:** wontfix

Descartado: usaba la API interna de la suscripción de Copilot, no documentada para terceros. Se sustituye por dos vías oficiales:

- **Embeddings**: GitHub Models con un token personal (`models:read`), cubierto en el ticket 06.
- **Chat**: Copilot SDK oficial, en la configuración del modelo de chat (punto 2 de `.scratch/backlog.md`).
