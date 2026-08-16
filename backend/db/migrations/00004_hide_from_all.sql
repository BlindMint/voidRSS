-- +goose Up
ALTER TABLE feeds ADD COLUMN hide_from_all INTEGER NOT NULL DEFAULT 0
    CHECK(hide_from_all IN (0, 1));

-- +goose Down
ALTER TABLE feeds DROP COLUMN hide_from_all;
