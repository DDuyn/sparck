# 03: Proteger las peticiones que modifican

**What to build:** Ninguna web ajena puede modificar nada en Sparck a través del navegador del usuario. Toda petición que no sea `GET`/`HEAD` se rechaza si su `Origin` (o, en su defecto, `Referer`) no coincide con la dirección del servidor, y cualquier petición con una cabecera `Host` que no sea la del servidor se rechaza (DNS rebinding). Va antes de cualquier formulario de configuración.

**Blocked by:** —

**Status:** ready-for-agent

- [ ] Middleware en `internal/web` aplicado a todas las rutas.
- [ ] `Host` distinto de la dirección configurada (o de `localhost`/`127.0.0.1` con el mismo puerto) → `403`.
- [ ] Petición que modifica sin `Origin`/`Referer`, o con uno ajeno → `403`; con el propio → pasa.
- [ ] Tests HTTP con `httptest`: `GET` normal pasa; `POST` con `Origin` ajeno, sin `Origin` y con `Host` ajeno se rechazan; `POST` con el `Origin` propio pasa.
- [ ] Documentado en `PRODUCT.md` (contrato web) y en `docs/ARCHITECTURE.md`.
