SELECT content, type, title, spec_id, spec_slug, frontmatter_json
FROM documents
WHERE source = ? AND rel_path = ?;