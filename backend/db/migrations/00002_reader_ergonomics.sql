-- +goose Up
CREATE TABLE source_tags (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL,
    normalized_name TEXT NOT NULL UNIQUE,
    created_at INTEGER NOT NULL
);

UPDATE feeds
SET extraction_mode='inherit'
WHERE extraction_mode='manual';

CREATE TABLE article_source_tags (
    article_id INTEGER NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
    tag_id INTEGER NOT NULL REFERENCES source_tags(id) ON DELETE CASCADE,
    PRIMARY KEY(article_id, tag_id)
);

CREATE INDEX article_source_tags_tag_idx
ON article_source_tags(tag_id, article_id);

CREATE TABLE refresh_operations (
    id TEXT PRIMARY KEY,
    scope TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'running',
    total INTEGER NOT NULL DEFAULT 0,
    completed INTEGER NOT NULL DEFAULT 0,
    succeeded INTEGER NOT NULL DEFAULT 0,
    failed INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE INDEX refresh_operations_updated_idx
ON refresh_operations(updated_at DESC);

CREATE TABLE refresh_operation_feeds (
    operation_id TEXT NOT NULL REFERENCES refresh_operations(id) ON DELETE CASCADE,
    feed_id INTEGER NOT NULL REFERENCES feeds(id) ON DELETE CASCADE,
    status TEXT NOT NULL DEFAULT 'pending',
    error TEXT NOT NULL DEFAULT '',
    PRIMARY KEY(operation_id, feed_id)
);

-- +goose Down
DROP TABLE IF EXISTS refresh_operation_feeds;
DROP TABLE IF EXISTS refresh_operations;
DROP TABLE IF EXISTS article_source_tags;
DROP TABLE IF EXISTS source_tags;
