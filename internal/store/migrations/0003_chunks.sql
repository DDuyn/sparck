-- Fragmentos (secciones de un Documento) y su índice de texto completo.
-- Sustituyen al índice por Documento de 0001: ahora la búsqueda apunta a la
-- sección exacta.

DROP TRIGGER documents_ai;
DROP TRIGGER documents_ad;
DROP TRIGGER documents_au;
DROP TABLE documents_fts;

CREATE TABLE chunks (
	id             INTEGER PRIMARY KEY,
	doc_id         INTEGER NOT NULL REFERENCES documents (id) ON DELETE CASCADE,
	ord            INTEGER NOT NULL,
	heading_path   TEXT NOT NULL,
	anchor         TEXT NOT NULL,
	content        TEXT NOT NULL,
	token_estimate INTEGER NOT NULL,
	UNIQUE (doc_id, ord)
);

-- Índice de texto completo ligado a chunks: los triggers lo mantienen
-- sincronizado, de modo que nunca quedan filas huérfanas. Indexa la ruta de
-- encabezados además del texto, para que un término que solo aparece en un
-- encabezado también encuentre la sección.
CREATE VIRTUAL TABLE chunks_fts USING fts5(
	heading_path,
	content,
	content = 'chunks',
	content_rowid = 'id',
	tokenize = 'unicode61 remove_diacritics 2'
);

CREATE TRIGGER chunks_ai AFTER INSERT ON chunks BEGIN
	INSERT INTO chunks_fts (rowid, heading_path, content) VALUES (new.id, new.heading_path, new.content);
END;

CREATE TRIGGER chunks_ad AFTER DELETE ON chunks BEGIN
	INSERT INTO chunks_fts (chunks_fts, rowid, heading_path, content) VALUES ('delete', old.id, old.heading_path, old.content);
END;

CREATE TRIGGER chunks_au AFTER UPDATE ON chunks BEGIN
	INSERT INTO chunks_fts (chunks_fts, rowid, heading_path, content) VALUES ('delete', old.id, old.heading_path, old.content);
	INSERT INTO chunks_fts (rowid, heading_path, content) VALUES (new.id, new.heading_path, new.content);
END;

-- Los Documentos ya indexados todavía no tienen Fragmentos. Vaciar su hash
-- hace que el próximo Index los vea como modificados y los fragmente.
UPDATE documents SET hash = '';
