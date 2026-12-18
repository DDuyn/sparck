# 03: Fragmentos por encabezados

**What to build:** La búsqueda apunta a la sección exacta. Cada Documento se divide en Fragmentos por H1–H3; cada resultado muestra el Documento con su mejor Fragmento, su breadcrumb (p.ej. "Constitución › Principios › III"), su ancla y un snippet con los términos resaltados.

**Blocked by:** 01

**Status:** ready-for-agent

- [ ] División por H1–H3; el texto previo al primer encabezado forma su propio Fragmento.
- [ ] Cada Fragmento guarda breadcrumb y ancla compatibles con los ids de encabezado que generará el renderizador Markdown.
- [ ] Líneas `#` dentro de bloques de código no se tratan como encabezados.
- [ ] Secciones > ~800 tokens se parten por párrafos con un pequeño solape.
- [ ] Resultados agrupados por Documento (un resultado por Documento, con su mejor Fragmento).
- [ ] Snippet con los términos coincidentes resaltados.
- [ ] `library search` muestra breadcrumb y snippet.
- [ ] Tests de integración sobre la fachada con fixtures que cubren anidamiento, preámbulo, código y secciones largas.
