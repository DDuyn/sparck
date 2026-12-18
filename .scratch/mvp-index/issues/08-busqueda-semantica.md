# 08: Búsqueda semántica

**What to build:** Con un Proveedor de embeddings configurado, la búsqueda encuentra Documentos relevantes aunque no compartan palabras con la consulta, combinando texto y semántica. Sin Proveedor (`none`) o si falla, la búsqueda sigue funcionando solo por texto. Los embeddings se calculan en segundo plano sin bloquear indexado ni búsqueda.

**Blocked by:** 03, 04

**Status:** ready-for-agent

- [x] Interfaz `Embedder` (embed de lotes de textos, nombre de modelo) como única costura interna; inyectable en `Open`.
- [x] Proveedor `none` y selección por configuración.
- [x] Vectores float32 guardados por Fragmento y modelo; texto embebido = título › breadcrumb + contenido.
- [x] Cola asíncrona por lotes (`batch_size`); solo Fragmentos nuevos o modificados.
- [x] Cambiar de modelo invalida y recalcula los vectores.
- [x] Búsqueda: top 50 FTS + top 50 coseno, fusionados con RRF (k=60), agrupados por Documento.
- [x] Degradación a solo FTS si el embedder falla o no hay vectores, sin error.
- [x] `Status` expone embeddings pendientes.
- [x] Tests de integración con un embedder falso determinista (sinónimos definidos en el test): consulta sin palabras en común encuentra el Documento; degradación; invalidación por modelo.
