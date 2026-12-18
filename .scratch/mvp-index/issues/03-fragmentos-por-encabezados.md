# 03: Fragmentos por encabezados

**What to build:** La búsqueda apunta a la sección exacta. Cada Documento se divide en Fragmentos por H1–H3; cada resultado muestra el Documento con su mejor Fragmento, su breadcrumb (p.ej. "Constitución › Principios › III"), su ancla y un snippet con los términos resaltados.

**Blocked by:** 00

**Status:** ready-for-agent

- [x] División por H1–H3; el texto previo al primer encabezado forma su propio Fragmento.
- [x] Cada Fragmento guarda breadcrumb y ancla compatibles con los ids de encabezado que generará el renderizador Markdown.
- [x] Líneas `#` dentro de bloques de código no se tratan como encabezados.
- [x] Secciones > ~800 tokens se parten por párrafos con un pequeño solape.
- [x] Resultados agrupados por Documento (un resultado por Documento, con su mejor Fragmento).
- [x] Snippet con los términos coincidentes resaltados.
- [x] `library search` muestra breadcrumb y snippet.
- [x] Tests de integración sobre la fachada con fixtures que cubren anidamiento, preámbulo, código y secciones largas.
