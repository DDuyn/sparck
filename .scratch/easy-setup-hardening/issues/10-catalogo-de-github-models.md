# 10: Listar los modelos de GitHub Models desde su catálogo

**What to build:** La historia 21 pide elegir el modelo de una lista cuando la API lo permita. Para GitHub Models, `CanListModels` devuelve false (`internal/embedding/embedding.go:110`) y la interfaz ofrece un `datalist` fijo (`internal/web/embeddings.go:42-43`). GitHub Models tiene una API de catálogo (`/catalog/models`), que habría que comprobar primero en la documentación oficial.

**Origen:** retro, hallazgo 10 (baja). Historia 21 de `easy-setup`.

**Blocked by:** —

**Status:** needs-info

- [ ] Confirmar en la documentación oficial el endpoint del catálogo, su autenticación y cómo filtrar los modelos de embeddings.
- [ ] Si existe: «Listar modelos» en GitHub Models con solo los modelos de embeddings, contra un `httptest.Server`.
- [ ] Si no: anotar la razón aquí y cerrar como `wontfix`.
