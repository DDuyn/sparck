DELETE FROM links
WHERE from_doc = (SELECT id FROM documents WHERE source = ? AND rel_path = ?);