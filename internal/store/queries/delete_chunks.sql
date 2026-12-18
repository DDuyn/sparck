DELETE FROM chunks
WHERE doc_id = (SELECT id FROM documents WHERE source = ? AND rel_path = ?);
