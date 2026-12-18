SELECT d.source, d.rel_path, -bm25(documents_fts),
       d.type, d.title, d.spec_id, d.spec_slug, d.frontmatter_json
FROM documents_fts
JOIN documents d ON d.id = documents_fts.rowid
WHERE documents_fts MATCH ?1
  AND (?2 = '' OR d.source  = ?2)
  AND (?3 = '' OR d.type    = ?3)
  AND (?4 = '' OR d.spec_id = ?4)
ORDER BY bm25(documents_fts);