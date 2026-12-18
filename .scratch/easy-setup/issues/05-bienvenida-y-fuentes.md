# 05: Bienvenida y gestión de Fuentes desde la interfaz

**What to build:** Sin Fuentes, `/` lleva a `/welcome`, que pide la carpeta del proyecto. En `/settings` se ven, añaden, editan y quitan Fuentes. Al guardar se escribe el YAML y se aplica con `Reconfigure`, sin reiniciar.

**Blocked by:** 03, 04

**Status:** ready-for-agent

- [ ] `/` redirige a `/welcome` si no hay Fuentes; con Fuentes, la bienvenida no estorba.
- [ ] Al escribir o pegar una ruta (htmx), se indica si existe, si es una carpeta y cuántos `.md` encontraría con los `include`/`exclude` actuales.
- [ ] El nombre se propone a partir del nombre de la carpeta y se puede cambiar.
- [ ] Editar `include`/`exclude` y quitar Fuentes.
- [ ] Errores de validación en castellano junto al campo que falla (ruta inexistente, nombre repetido, nombre con `/`).
- [ ] Tras guardar se ve el progreso del indexado en el indicador de estado.
- [ ] `/settings` muestra la ruta del archivo de configuración en uso y avisa si guardar va a perder comentarios.
- [ ] Enlace a `/settings` visible en la interfaz.
- [ ] Tests HTTP: redirección a bienvenida, validación de ruta con recuento, guardar y ver Documentos nuevos en la búsqueda, errores por campo, página completa vs parcial según `HX-Request`.
- [ ] `PRODUCT.md` (rutas web) y README (primer arranque) actualizados.
