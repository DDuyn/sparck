CREATE TABLE documents (
	id       INTEGER PRIMARY KEY,
	source   TEXT NOT NULL,
	rel_path TEXT NOT NULL,
	content  TEXT NOT NULL,
	hash     TEXT NOT NULL,
	UNIQUE (source, rel_path)
);

-- Índice de texto completo ligado a documents: los triggers lo mantienen
-- sincronizado, de modo que nunca quedan filas huérfanas.
CREATE VIRTUAL TABLE documents_fts USING fts5(
	content,
	content = 'documents',
	content_rowid = 'id',
	tokenize = 'unicode61 remove_diacritics 2'
);

CREATE TRIGGER documents_ai AFTER INSERT ON documents BEGIN
	INSERT INTO documents_fts(rowid, content) VALUES (new.id, new.content);
END;

CREATE TRIGGER documents_ad AFTER DELETE ON documents BEGIN
	INSERT INTO documents_fts(documents_fts, rowid, content) VALUES ('delete', old.id, old.content);
END;

CREATE TRIGGER documents_au AFTER UPDATE ON documents BEGIN
	INSERT INTO documents_fts(documents_fts, rowid, content) VALUES ('delete', old.id, old.content);
	INSERT INTO documents_fts(rowid, content) VALUES (new.id, new.content);
END;
