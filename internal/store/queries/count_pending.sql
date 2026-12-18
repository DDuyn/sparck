SELECT count(*)
FROM chunks c
LEFT JOIN embeddings e ON e.chunk_id = c.id AND e.model = ?1
WHERE e.chunk_id IS NULL;