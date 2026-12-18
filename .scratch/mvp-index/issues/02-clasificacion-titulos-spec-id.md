# 02: Clasificación, títulos e id de spec

**What to build:** Cada Documento indexado tiene un Tipo (constitución, spec, plan, tasks, artefacto de spec, skill, doc…), un título legible y, si vive en `specs/<id>-<slug>/`, su id y slug de spec. El usuario puede filtrar la búsqueda por Fuente, Tipo e id de spec, desde la fachada y desde `library search`.

**Blocked by:** 00

**Status:** ready-for-agent

- [ ] Reglas de Clasificación como lista ordenada de globs sobre la ruta relativa; la primera que encaja gana.
- [ ] Reglas por defecto orientadas a speckit; redefinibles en `library.yaml`.
- [ ] Extracción de id y slug de spec de rutas `specs/<id>-<slug>/...`.
- [ ] Título: frontmatter `title` → primer H1 → nombre del archivo.
- [ ] Frontmatter YAML leído y guardado con el Documento.
- [ ] Resultados de búsqueda incluyen Tipo, título e id de spec.
- [ ] Filtros por Fuente, Tipo e id de spec en `Search` y flags equivalentes en la CLI.
- [ ] Tests de integración sobre la fachada que cubren reglas por defecto, reglas personalizadas, títulos y filtros.
