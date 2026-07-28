package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

func validateWebFeedDefinition(definition WebFeedDefinition) error {
	definition.ItemSelector = strings.TrimSpace(definition.ItemSelector)
	definition.TitleSelector = strings.TrimSpace(definition.TitleSelector)
	definition.LinkSelector = strings.TrimSpace(definition.LinkSelector)
	if definition.ItemSelector == "" {
		return errors.New("item selector is required")
	}
	if definition.TitleSelector == "" {
		return errors.New("title selector is required")
	}
	if definition.LinkSelector == "" {
		return errors.New("link selector is required")
	}
	for name, value := range map[string]string{
		"item": definition.ItemSelector, "title": definition.TitleSelector,
		"link": definition.LinkSelector, "content": definition.ContentSelector,
		"summary": definition.SummarySelector, "date": definition.DateSelector,
		"date format": definition.DateFormat, "author": definition.AuthorSelector,
		"thumbnail": definition.ThumbnailSelector,
	} {
		if len(value) > 1000 {
			return fmt.Errorf("%s selector is too long", name)
		}
	}
	return nil
}

func (s *Store) CreateWebFeed(
	ctx context.Context,
	rawURL string,
	title string,
	folderIDs []int64,
	definition WebFeedDefinition,
) (Feed, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" || len(rawURL) > 4096 {
		return Feed{}, errors.New("source URL is required")
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = rawURL
	}
	if err := validateWebFeedDefinition(definition); err != nil {
		return Feed{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Feed{}, err
	}
	defer tx.Rollback()
	now := nowMS()
	result, err := tx.ExecContext(ctx, `
		INSERT INTO feeds(url, title, next_fetch_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?)
	`, rawURL, title, now, now, now)
	if err != nil {
		return Feed{}, fmt.Errorf("create web feed: %w", err)
	}
	feedID, _ := result.LastInsertId()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO web_feed_definitions(
			feed_id, item_selector, title_selector, link_selector, content_selector,
			summary_selector, date_selector, date_format, author_selector,
			thumbnail_selector, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, feedID, strings.TrimSpace(definition.ItemSelector),
		strings.TrimSpace(definition.TitleSelector), strings.TrimSpace(definition.LinkSelector),
		strings.TrimSpace(definition.ContentSelector), strings.TrimSpace(definition.SummarySelector),
		strings.TrimSpace(definition.DateSelector), strings.TrimSpace(definition.DateFormat),
		strings.TrimSpace(definition.AuthorSelector),
		strings.TrimSpace(definition.ThumbnailSelector), now, now); err != nil {
		return Feed{}, err
	}
	for _, folderID := range uniqueIDs(folderIDs) {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO feed_folders(feed_id, folder_id) VALUES (?, ?)", feedID, folderID,
		); err != nil {
			return Feed{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Feed{}, err
	}
	return s.Feed(ctx, feedID)
}

func (s *Store) UpdateWebFeedDefinition(
	ctx context.Context,
	feedID int64,
	definition WebFeedDefinition,
) error {
	if err := validateWebFeedDefinition(definition); err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `
		UPDATE web_feed_definitions SET
			item_selector=?, title_selector=?, link_selector=?, content_selector=?,
			summary_selector=?, date_selector=?, date_format=?, author_selector=?,
			thumbnail_selector=?, updated_at=?
		WHERE feed_id=?
	`, strings.TrimSpace(definition.ItemSelector), strings.TrimSpace(definition.TitleSelector),
		strings.TrimSpace(definition.LinkSelector), strings.TrimSpace(definition.ContentSelector),
		strings.TrimSpace(definition.SummarySelector), strings.TrimSpace(definition.DateSelector),
		strings.TrimSpace(definition.DateFormat), strings.TrimSpace(definition.AuthorSelector),
		strings.TrimSpace(definition.ThumbnailSelector), nowMS(), feedID)
	if err != nil {
		return err
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) SetWebFeedDefinition(
	ctx context.Context,
	feedID int64,
	definition WebFeedDefinition,
) error {
	if err := validateWebFeedDefinition(definition); err != nil {
		return err
	}
	now := nowMS()
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO web_feed_definitions(
			feed_id, item_selector, title_selector, link_selector, content_selector,
			summary_selector, date_selector, date_format, author_selector,
			thumbnail_selector, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(feed_id) DO UPDATE SET
			item_selector=excluded.item_selector,
			title_selector=excluded.title_selector,
			link_selector=excluded.link_selector,
			content_selector=excluded.content_selector,
			summary_selector=excluded.summary_selector,
			date_selector=excluded.date_selector,
			date_format=excluded.date_format,
			author_selector=excluded.author_selector,
			thumbnail_selector=excluded.thumbnail_selector,
			updated_at=excluded.updated_at
	`, feedID, strings.TrimSpace(definition.ItemSelector),
		strings.TrimSpace(definition.TitleSelector), strings.TrimSpace(definition.LinkSelector),
		strings.TrimSpace(definition.ContentSelector), strings.TrimSpace(definition.SummarySelector),
		strings.TrimSpace(definition.DateSelector), strings.TrimSpace(definition.DateFormat),
		strings.TrimSpace(definition.AuthorSelector),
		strings.TrimSpace(definition.ThumbnailSelector), now, now)
	return err
}

func (s *Store) webFeedDefinition(
	ctx context.Context,
	feedID int64,
) (*WebFeedDefinition, error) {
	var definition WebFeedDefinition
	err := s.db.QueryRowContext(ctx, `
		SELECT item_selector, title_selector, link_selector, content_selector,
			summary_selector, date_selector, date_format, author_selector,
			thumbnail_selector
		FROM web_feed_definitions WHERE feed_id=?
	`, feedID).Scan(
		&definition.ItemSelector, &definition.TitleSelector, &definition.LinkSelector,
		&definition.ContentSelector, &definition.SummarySelector, &definition.DateSelector,
		&definition.DateFormat, &definition.AuthorSelector, &definition.ThumbnailSelector,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &definition, nil
}
