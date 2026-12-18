-- Documentos de la misma Fuente que enlazan a ?2 (ruta dentro de la Fuente ?1).
SELECT d.source, d.rel_path, d.type, d.title
FROM links l
JOIN documents d ON d.id = l.from_doc
WHERE d.source = ? AND l.to_path = ?
ORDER BY d.rel_path;