# 09: Mostrar todos los errores del formulario a la vez

**What to build:** Al guardar Fuentes, la validación muestra un solo error por envío: el primero que devuelve `Validate` (`internal/web/settings.go:144-150`). Con varios campos mal, el usuario los corrige de uno en uno.

**Origen:** retro, hallazgo 10 (baja). Historia 15 de `easy-setup`.

**Blocked by:** 01

**Status:** ready-for-agent

- [ ] La validación devuelve todos los errores por campo (Fuente, campo, código), no solo el primero.
- [ ] Cada error aparece junto a su campo, en castellano.
- [ ] Test HTTP con dos Fuentes mal en campos distintos → los dos errores en la misma respuesta.
