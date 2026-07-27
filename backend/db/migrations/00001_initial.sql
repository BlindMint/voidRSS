-- +goose Up
PRAGMA foreign_keys = ON;
PRAGMA auto_vacuum = INCREMENTAL;

CREATE TABLE settings (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE TABLE folders (
    id INTEGER PRIMARY KEY,
    parent_id INTEGER REFERENCES folders(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    position INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    UNIQUE(parent_id, name)
);

CREATE TABLE feeds (
    id INTEGER PRIMARY KEY,
    url TEXT NOT NULL UNIQUE,
    self_url TEXT NOT NULL DEFAULT '',
    site_url TEXT NOT NULL DEFAULT '',
    title TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    icon_url TEXT NOT NULL DEFAULT '',
    enabled INTEGER NOT NULL DEFAULT 1 CHECK(enabled IN (0, 1)),
    etag TEXT NOT NULL DEFAULT '',
    last_modified TEXT NOT NULL DEFAULT '',
    last_checked_at INTEGER,
    last_success_at INTEGER,
    next_fetch_at INTEGER NOT NULL,
    consecutive_failures INTEGER NOT NULL DEFAULT 0,
    last_error TEXT NOT NULL DEFAULT '',
    refresh_interval_seconds INTEGER NOT NULL DEFAULT 3600,
    extraction_mode TEXT NOT NULL DEFAULT 'inherit',
    extraction_include_selector TEXT NOT NULL DEFAULT '',
    extraction_exclude_selector TEXT NOT NULL DEFAULT '',
    identity_policy TEXT NOT NULL DEFAULT 'guid',
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE INDEX feeds_due_idx ON feeds(enabled, next_fetch_at);

CREATE TABLE feed_folders (
    feed_id INTEGER NOT NULL REFERENCES feeds(id) ON DELETE CASCADE,
    folder_id INTEGER NOT NULL REFERENCES folders(id) ON DELETE CASCADE,
    PRIMARY KEY(feed_id, folder_id)
);

CREATE TABLE articles (
    id INTEGER PRIMARY KEY,
    feed_id INTEGER NOT NULL REFERENCES feeds(id) ON DELETE CASCADE,
    external_id TEXT NOT NULL,
    url TEXT NOT NULL DEFAULT '',
    title TEXT NOT NULL DEFAULT '',
    author TEXT NOT NULL DEFAULT '',
    content_html TEXT NOT NULL DEFAULT '',
    extracted_html TEXT NOT NULL DEFAULT '',
    plain_text TEXT NOT NULL DEFAULT '',
    summary TEXT NOT NULL DEFAULT '',
    thumbnail_url TEXT NOT NULL DEFAULT '',
    published_at INTEGER,
    sort_at INTEGER NOT NULL,
    fetched_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    content_hash TEXT NOT NULL,
    read_at INTEGER,
    starred_at INTEGER,
    archived_at INTEGER,
    extraction_status TEXT NOT NULL DEFAULT 'none',
    reading_time_minutes INTEGER NOT NULL DEFAULT 0,
    duplicate_cluster_id INTEGER,
    UNIQUE(feed_id, external_id)
);

CREATE INDEX articles_feed_sort_idx ON articles(feed_id, sort_at DESC, id DESC);
CREATE INDEX articles_sort_idx ON articles(sort_at DESC, id DESC);
CREATE INDEX articles_unread_idx ON articles(read_at, sort_at DESC, id DESC);
CREATE INDEX articles_starred_idx ON articles(starred_at, sort_at DESC, id DESC);

CREATE TABLE article_aliases (
    feed_id INTEGER NOT NULL REFERENCES feeds(id) ON DELETE CASCADE,
    alias TEXT NOT NULL,
    article_id INTEGER NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
    PRIMARY KEY(feed_id, alias)
);

CREATE TABLE enclosures (
    id INTEGER PRIMARY KEY,
    article_id INTEGER NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
    url TEXT NOT NULL,
    mime_type TEXT NOT NULL DEFAULT '',
    title TEXT NOT NULL DEFAULT '',
    size_bytes INTEGER,
    duration_seconds INTEGER,
    UNIQUE(article_id, url)
);

CREATE TABLE labels (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL UNIQUE COLLATE NOCASE,
    color TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE TABLE article_labels (
    article_id INTEGER NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
    label_id INTEGER NOT NULL REFERENCES labels(id) ON DELETE CASCADE,
    PRIMARY KEY(article_id, label_id)
);

CREATE TABLE saved_views (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL UNIQUE COLLATE NOCASE,
    query TEXT NOT NULL,
    sort TEXT NOT NULL DEFAULT 'newest',
    layout TEXT NOT NULL DEFAULT 'split',
    position INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE TABLE rules (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL,
    query TEXT NOT NULL,
    actions_json TEXT NOT NULL,
    enabled INTEGER NOT NULL DEFAULT 1 CHECK(enabled IN (0, 1)),
    position INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE TABLE jobs (
    id INTEGER PRIMARY KEY,
    kind TEXT NOT NULL,
    dedupe_key TEXT NOT NULL,
    payload_json TEXT NOT NULL DEFAULT '{}',
    status TEXT NOT NULL DEFAULT 'pending',
    run_at INTEGER NOT NULL,
    attempts INTEGER NOT NULL DEFAULT 0,
    lease_until INTEGER,
    last_error TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE UNIQUE INDEX jobs_active_unique_idx
ON jobs(kind, dedupe_key)
WHERE status IN ('pending', 'running');
CREATE INDEX jobs_due_idx ON jobs(status, run_at);

CREATE TABLE change_log (
    seq INTEGER PRIMARY KEY AUTOINCREMENT,
    entity_type TEXT NOT NULL,
    entity_id INTEGER NOT NULL,
    operation TEXT NOT NULL,
    payload_json TEXT NOT NULL DEFAULT '{}',
    created_at INTEGER NOT NULL
);

CREATE TABLE processed_mutations (
    mutation_id TEXT PRIMARY KEY,
    response_json TEXT NOT NULL,
    processed_at INTEGER NOT NULL
);

CREATE TABLE fetch_log (
    id INTEGER PRIMARY KEY,
    feed_id INTEGER NOT NULL REFERENCES feeds(id) ON DELETE CASCADE,
    started_at INTEGER NOT NULL,
    duration_ms INTEGER NOT NULL,
    status_code INTEGER NOT NULL DEFAULT 0,
    bytes INTEGER NOT NULL DEFAULT 0,
    new_articles INTEGER NOT NULL DEFAULT 0,
    updated_articles INTEGER NOT NULL DEFAULT 0,
    error TEXT NOT NULL DEFAULT ''
);

CREATE INDEX fetch_log_feed_idx ON fetch_log(feed_id, started_at DESC);

CREATE VIRTUAL TABLE articles_fts USING fts5(
    title,
    author,
    plain_text,
    content='articles',
    content_rowid='id',
    tokenize='unicode61 remove_diacritics 2'
);

-- +goose StatementBegin
CREATE TRIGGER articles_fts_insert AFTER INSERT ON articles BEGIN
    INSERT INTO articles_fts(rowid, title, author, plain_text)
    VALUES (new.id, new.title, new.author, new.plain_text);
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER articles_fts_delete AFTER DELETE ON articles BEGIN
    INSERT INTO articles_fts(articles_fts, rowid, title, author, plain_text)
    VALUES ('delete', old.id, old.title, old.author, old.plain_text);
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER articles_fts_update AFTER UPDATE OF title, author, plain_text ON articles BEGIN
    INSERT INTO articles_fts(articles_fts, rowid, title, author, plain_text)
    VALUES ('delete', old.id, old.title, old.author, old.plain_text);
    INSERT INTO articles_fts(rowid, title, author, plain_text)
    VALUES (new.id, new.title, new.author, new.plain_text);
END;
-- +goose StatementEnd

INSERT INTO settings(key, value, updated_at) VALUES
    ('appearance', '{"theme":"system","density":"comfortable","uiFont":"system","readerFont":"spectral","readerWidth":720,"fontSize":18,"lineHeight":1.65,"sidebarWidth":224,"sidebarCollapsed":false,"articleListRatio":0.32,"showFeedIcons":true}', unixepoch('subsec') * 1000),
    ('reading', '{"markRead":"open","defaultView":"split","showThumbnails":true,"extractionMode":"smart"}', unixepoch('subsec') * 1000),
    ('cleanup', '{"enabled":false,"maxAgeDays":180,"maxArticlesPerFeed":2000,"protectUnread":true,"protectStarred":true,"protectLabelled":true}', unixepoch('subsec') * 1000);

-- +goose Down
DROP TABLE IF EXISTS articles_fts;
DROP TABLE IF EXISTS fetch_log;
DROP TABLE IF EXISTS processed_mutations;
DROP TABLE IF EXISTS change_log;
DROP TABLE IF EXISTS jobs;
DROP TABLE IF EXISTS rules;
DROP TABLE IF EXISTS saved_views;
DROP TABLE IF EXISTS article_labels;
DROP TABLE IF EXISTS labels;
DROP TABLE IF EXISTS enclosures;
DROP TABLE IF EXISTS article_aliases;
DROP TABLE IF EXISTS articles;
DROP TABLE IF EXISTS feed_folders;
DROP TABLE IF EXISTS feeds;
DROP TABLE IF EXISTS folders;
DROP TABLE IF EXISTS settings;
