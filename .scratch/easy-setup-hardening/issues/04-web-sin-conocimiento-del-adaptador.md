# 04: La web no duplica lo que sabe el adaptador `embedding`

**What to build:** `internal/web/embeddings.go:18-75` repite los endpoints por defecto de `internal/embedding/http.go:15-16`, `presetOf` deduce la opción a partir del host y la web vuelve a calcular la prioridad de la clave (`api_key_env` > clave tecleada > `api_key_ref`, que ya vive en `embeddingSettings`). Para hacerlo, la fachada exporta utilidades superficiales (`GitHubModelsEndpoint`, `IsGitHubModels`, y `SaveCredential`, `CredentialHint` y `HasCredential` por separado, `internal/web/web.go:40-44`). Cambiar un endpoint o el orden de resolución obliga hoy a tocar tres paquetes.

**Origen:** retro, hallazgo 4 (media).

**Blocked by:** 01

**Status:** ready-for-agent

- [ ] Los endpoints por defecto y la prioridad de la clave viven en un solo sitio.
- [ ] La interfaz `web.Library` pierde los métodos de Credenciales sueltos a favor de una operación que reciba la configuración y la clave tecleada.
- [ ] Refactor sin cambio de comportamiento: los tests de `tests/webembeddings_test.go` y `tests/credentials_test.go` siguen en verde.
