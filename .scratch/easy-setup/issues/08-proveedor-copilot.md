# 08: Proveedor GitHub Copilot (suscripción)

**What to build:** Opción «GitHub Copilot» en la configuración de embeddings. El usuario inicia sesión con su cuenta de GitHub mediante un código de dispositivo, también en GitHub Enterprise, y Sparck usa su suscripción de Copilot para los embeddings, sin claves que gestionar.

**Blocked by:** 06

**Status:** needs-info

Pendiente antes de empezar (ver «Preguntas abiertas» en la spec):
- Confirmar con la empresa que se puede usar la API de la suscripción de Copilot fuera de los clientes oficiales.
- Qué identificador de aplicación OAuth usar en el flujo de código de dispositivo.
- Qué modelos de embeddings expone la suscripción.

- [ ] Adaptador nuevo detrás de la interfaz `Embedder`, con «probar conexión» y «listar modelos».
- [ ] Inicio de sesión desde la interfaz: muestra el código y el enlace de GitHub, espera a que se complete y guarda el token de GitHub en `credentials.json` (`0600`).
- [ ] Intercambio del token de GitHub por el token de Copilot, de vida corta, renovado automáticamente al caducar.
- [ ] Admite GitHub.com y GitHub Enterprise (dominio configurable).
- [ ] Cerrar sesión borra el token.
- [ ] Errores claros: sin suscripción, token revocado, sin conexión.
- [ ] Tests contra un `httptest.Server` que simula el flujo de dispositivo, el intercambio y la renovación del token y el endpoint de embeddings; ningún test sale a la red.
- [ ] `PRODUCT.md`, README y `GLOSSARY.md` (si hace falta) actualizados.
