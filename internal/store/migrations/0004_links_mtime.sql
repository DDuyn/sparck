-- Enlaces entre Documentos (para los backlinks) y fecha de modificación de cada
-- archivo (para "recientes").
--
-- Los enlaces se guardan por (Documento de origen, ruta de destino) y no por id
-- de destino: un enlace a un .md que todavía no está indexado cuenta en cuanto
-- aparezca, sin depender del orden en que se indexe.

ALTER TABLE documents ADD COLUMN mtime INTEGER NOT NULL DEFAULT 0;

CREATE TABLE links (
	from_doc INTEGER NOT NULL REFERENCES documents (id) ON DELETE CASCADE,
	to_path  TEXT NOT NULL,
	PRIMARY KEY (from_doc, to_path)
);

CREATE INDEX links_to_path ON links (to_path);

-- Los Documentos ya indexados no tienen enlaces ni fecha. Vaciar su hash hace
-- que el próximo Index los vea como modificados y los reprocese.
UPDATE documents SET hash = '';