-- Fragmentos por id (?1 es un array JSON de ids), con su Documento y el arranque
-- de su texto como snippet.
SELECT c.id, d.source, d.rel_path, d.type, d.title, d.spec_id, d.spec_slug, d.frontmatter_json,
       c.heading_path, c.anchor, substr(c.content, 1, 240)
FROM chunks c
JOIN documents d ON d.id = c.doc_id
WHERE c.id IN (SELECT value FROM json_each(?1));