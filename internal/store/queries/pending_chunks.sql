-- Fragmentos sin vector del modelo ?1 (los que no tienen ninguno, o solo uno de
-- otro modelo), en orden. ?2 es el máximo a devolver.
SELECT c.id, d.title, c.heading_path, c.content
FROM chunks c
JOIN documents d ON d.id = c.doc_id
LEFT JOIN embeddings e ON e.chunk_id = c.id AND e.model = ?1
WHERE e.chunk_id IS NULL
ORDER BY c.id
LIMIT ?2;