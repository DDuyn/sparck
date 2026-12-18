-- Embeddings (vectores) de los Fragmentos para la búsqueda semántica.
--
-- Un vector por Fragmento y modelo: si cambia el modelo, los vectores del
-- anterior se descartan y se recalculan. El vector es un BLOB de float32 en
-- little-endian.

CREATE TABLE embeddings (
	chunk_id INTEGER PRIMARY KEY REFERENCES chunks (id) ON DELETE CASCADE,
	model    TEXT NOT NULL,
	dim      INTEGER NOT NULL,
	vector   BLOB NOT NULL
);

CREATE INDEX embeddings_model ON embeddings (model);

-- Cuando se borra un Fragmento (el Documento cambió o desapareció) se va su
-- vector. Las claves foráneas de SQLite no se aplican por defecto, y así no
-- quedan vectores huérfanos pase lo que pase.
CREATE TRIGGER embeddings_cleanup AFTER DELETE ON chunks BEGIN
	DELETE FROM embeddings WHERE chunk_id = old.id;
END;