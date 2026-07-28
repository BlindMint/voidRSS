-- +goose Up
CREATE TABLE web_feed_definitions (
    feed_id INTEGER PRIMARY KEY REFERENCES feeds(id) ON DELETE CASCADE,
    item_selector TEXT NOT NULL,
    title_selector TEXT NOT NULL,
    link_selector TEXT NOT NULL,
    content_selector TEXT NOT NULL DEFAULT '',
    summary_selector TEXT NOT NULL DEFAULT '',
    date_selector TEXT NOT NULL DEFAULT '',
    date_format TEXT NOT NULL DEFAULT '',
    author_selector TEXT NOT NULL DEFAULT '',
    thumbnail_selector TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

-- +goose Down
DROP TABLE web_feed_definitions;
