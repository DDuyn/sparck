INSERT INTO documents (source, rel_path, content, hash, type, title, spec_id, spec_slug, frontmatter_json, mtime)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (source, rel_path) DO UPDATE SET
	content          = excluded.content,
	hash             = excluded.hash,
	type             = excluded.type,
	title            = excluded.title,
	spec_id          = excluded.spec_id,
	spec_slug        = excluded.spec_slug,
	frontmatter_json = excluded.frontmatter_json,
	mtime            = excluded.mtime
RETURNING id;