-- Guarda el vector solo si el Fragmento sigue existiendo con el mismo contenido y
-- ruta con los que se calculó. Mientras el Proveedor calculaba, el Documento
-- pudo reindexarse: el Fragmento viejo se borra y el nuevo reutiliza su id, y el
-- vector del texto viejo no puede quedar asociado al texto nuevo.
-- ?1 id del Fragmento, ?2 modelo, ?3 dimensión, ?4 vector, ?5 contenido, ?6 ruta.
INSERT OR REPLACE INTO embeddings (chunk_id, model, dim, vector)
SELECT c.id, ?2, ?3, ?4
FROM chunks c
WHERE c.id = ?1 AND c.content = ?5 AND c.heading_path = ?6;