# 07: Decidir cuándo es obligatoria la review

**What to build:** En `easy-setup`, quien implementaba decidía si pasar `code-review`. Se revisaron el 04 y el 06, y las dos reviews encontraron fallos reales: una carrera entre `Watch` y `Reconfigure`, una clave que se filtraba en el texto de un error y el token de GitHub enviado a OpenAI. No se revisaron el 01, 02, 03, 05 ni el 07. El 03, la protección de peticiones (Host y CSRF), es seguridad y no tiene ni sección de comentarios. Los hallazgos 1 y 4 de la retro nacen en el 05 y el 06. Hay que fijar la regla y escribirla donde la lea quien cierra un ticket.

**Origen:** retro, hallazgo 7 (proceso).

**Blocked by:** —

**Status:** ready-for-human

- [ ] Decidir la regla. Por ejemplo: review siempre, o review obligatoria si el ticket toca seguridad, secretos, escritura de configuración o concurrencia.
- [ ] Escribirla en `AGENTS.md` (o en las normas de review que este repo use).
- [ ] Opcional: revisar a posteriori el ticket 03 de `easy-setup` (`c681078`, `cdcf25d`).
