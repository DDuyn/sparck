-- Vectores del modelo ?1 de los Fragmentos que cumplen los filtros ?2 Fuente,
-- ?3 Tipo y ?4 id de spec (vacío = sin filtro).
SELECT e.chunk_id, e.vector
FROM embeddings e
JOIN chunks c    ON c.id = e.chunk_id
JOIN documents d ON d.id = c.doc_id
WHERE e.model = ?1
  AND (?2 = '' OR d.source  = ?2)
  AND (?3 = '' OR d.type    = ?3)
  AND (?4 = '' OR d.spec_id = ?4);