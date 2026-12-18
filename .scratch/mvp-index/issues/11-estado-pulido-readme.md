# 11: Estado del indexado y acabado

**What to build:** El lector ve en la UI el estado del índice (nº de Documentos, Fragmentos, embeddings pendientes) actualizándose solo, puede alternar modo claro/oscuro, y cualquier persona puede clonar el repo y arrancar siguiendo el README con un `library.example.yaml` cuya primera Fuente es el propio repo.

**Blocked by:** 06, 07, 08

**Status:** ready-for-agent

- [ ] Indicador de estado como parcial con polling htmx (fachada `Status`).
- [ ] Modo claro/oscuro con CSS propio basado en variables; preferencia recordada.
- [ ] `library.example.yaml` con el propio repo como primera Fuente, clasificando tickets de `.scratch/**/issues/**` como `ticket` y `docs/adr/**` como `adr`.
- [ ] README: instalación, configuración, Proveedores soportados, uso de la CLI.
- [ ] Ninguna referencia a proyectos concretos en código, defaults ni documentación.
- [ ] Tests HTTP del parcial de estado.
