# 11: Guardar las Fuentes sin esperar al indexado de texto

**What to build:** `Reconfigure` indexa el texto de forma síncrona, así que el POST de Ajustes no responde hasta acabar el indexado. Con una carpeta grande, el formulario se queda esperando sin dar señales. La historia 16 de `easy-setup` pedía ver el progreso del indexado tras guardar.

**Origen:** retro, hallazgo 10 (baja). Historia 16 de `easy-setup` y comentario del ticket 05.

**Blocked by:** 03

**Status:** needs-triage

- [ ] Decidir si el indexado de texto pasa a segundo plano tras aplicar la configuración, sin romper la invariante «inválida → no cambia nada» ni la serialización con `Index`.
- [ ] El indicador de estado muestra el progreso del indexado de texto, no solo los embeddings pendientes.
- [ ] Tests de fachada y HTTP del nuevo comportamiento; `PRODUCT.md` actualizado.
