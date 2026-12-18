# 05: Lector web

**What to build:** `library serve` arranca la app en `http://localhost:7777`. El lector ve un layout de 3 zonas: árbol lateral (Fuente → Tipo → carpeta), el Documento renderizado en el centro y un panel derecho con el índice de contenidos. Los enlaces relativos entre `.md` navegan dentro de la app.

**Blocked by:** 02

**Status:** ready-for-agent

- [x] Subcomando `serve` que indexa al arrancar y sirve la web; assets embebidos en el binario (sin build de Node).
- [x] Árbol lateral por Fuente → Tipo → carpeta (fachada `Tree`).
- [x] Ruta de Documento por Fuente + ruta relativa, con metadatos (Tipo, Fuente, ruta, frontmatter).
- [x] Renderizado Markdown con GFM (tablas, listas de tareas), ids en encabezados, mermaid y resaltado de código en cliente.
- [x] Los ids de encabezado del HTML coinciden con las anclas de los Fragmentos (ticket 03): el renderizador reutiliza el generador de anclas de `mdparse` (hoy no exportado; exportarlo) en lugar del de goldmark, que descarta las letras no ASCII.
- [x] Test (fachada) que, para los fixtures, comprueba que el ancla de cada Fragmento existe como id en el HTML renderizado del Documento. Casos límite conocidos: `mdparse` quita `*` y comillas invertidas del texto del encabezado y colapsa espacios dobles; si el renderizador ve el texto sin esa limpieza, los ids podrían divergir.
- [x] TOC del Documento en el panel derecho.
- [x] Enlaces relativos a otros `.md` reescritos a rutas de la app.
- [x] Cada handler devuelve página completa o parcial según la cabecera `HX-Request`; navegación con `hx-push-url`.
- [x] 404 con mensaje claro para Documentos inexistentes.
- [x] Arquitectura de templates: layout + parciales reutilizables.
- [x] Tests HTTP con `httptest` sobre el servidor completo con una `Library` real sobre fixtures.
