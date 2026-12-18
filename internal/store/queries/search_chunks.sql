-- Fragmentos que casan con la consulta, del más relevante al menos.
-- ?1 consulta FTS, ?2 Fuente, ?3 Tipo, ?4 id de spec (vacío = sin filtro),
-- ?5 máximo de Fragmentos, ?6 y ?7 marcas de inicio y fin de coincidencia.
SELECT d.source, d.rel_path, d.type, d.title, d.spec_id, d.spec_slug, d.frontmatter_json,
       c.heading_path, c.anchor,
       -bm25(chunks_fts),
       snippet(chunks_fts, 1, ?6, ?7, '…', 20)
FROM chunks_fts
JOIN chunks c    ON c.id = chunks_fts.rowid
JOIN documents d ON d.id = c.doc_id
WHERE chunks_fts MATCH ?1
  AND (?2 = '' OR d.source  = ?2)
  AND (?3 = '' OR d.type    = ?3)
  AND (?4 = '' OR d.spec_id = ?4)
ORDER BY bm25(chunks_fts)
LIMIT ?5;
