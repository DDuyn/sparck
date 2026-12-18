INSERT INTO documents (source, rel_path, content, hash)
VALUES (?, ?, ?, ?)
ON CONFLICT (source, rel_path) DO UPDATE SET
	content = excluded.content,
	hash    = excluded.hash;
