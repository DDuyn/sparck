SELECT d.source, d.rel_path, -bm25(documents_fts)
FROM documents_fts
JOIN documents d ON d.id = documents_fts.rowid
WHERE documents_fts MATCH ?
ORDER BY bm25(documents_fts);
