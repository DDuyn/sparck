-- Solo se guardan preguntas con Respuesta: la primera de cada conversación le da
-- nombre. Las fechas van en segundos, así que a igualdad manda la última guardada.
SELECT c.conversation_id, f.question, c.last_asked_at
FROM (SELECT conversation_id, MIN(id) AS first_id, MAX(id) AS last_id, MAX(asked_at) AS last_asked_at
      FROM turns GROUP BY conversation_id) AS c
JOIN turns AS f ON f.id = c.first_id
ORDER BY c.last_asked_at DESC, c.last_id DESC
