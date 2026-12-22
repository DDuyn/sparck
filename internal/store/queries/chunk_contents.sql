-- Texto completo de los Fragmentos por id (?1 es un array JSON de ids).
SELECT id, content FROM chunks WHERE id IN (SELECT value FROM json_each(?1));
