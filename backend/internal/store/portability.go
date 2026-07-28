package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

func (s *Store) ArticlesForArchive(
	ctx context.Context,
	includeSaved bool,
	includeLabelled bool,
	includeState bool,
) ([]ArchiveArticle, error) {
	conditions := make([]string, 0, 3)
	if includeSaved {
		conditions = append(conditions, "a.starred_at IS NOT NULL")
	}
	if includeLabelled {
		conditions = append(conditions,
			"EXISTS(SELECT 1 FROM article_labels al WHERE al.article_id=a.id)")
	}
	if includeState {
		conditions = append(conditions, "a.read_at IS NOT NULL OR a.archived_at IS NOT NULL")
	}
	if len(conditions) == 0 {
		return []ArchiveArticle{}, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT a.id, f.url
		FROM articles a
		JOIN feeds f ON f.id=a.feed_id
		WHERE `+strings.Join(conditions, " OR ")+`
		ORDER BY a.sort_at DESC, a.id DESC
	`)
	if err != nil {
		return nil, err
	}
	type reference struct {
		id      int64
		feedURL string
	}
	references := make([]reference, 0)
	for rows.Next() {
		var item reference
		if err := rows.Scan(&item.id, &item.feedURL); err != nil {
			rows.Close()
			return nil, err
		}
		references = append(references, item)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	result := make([]ArchiveArticle, 0, len(references))
	for _, reference := range references {
		article, err := s.Article(ctx, reference.id)
		if err != nil {
			return nil, err
		}
		result = append(result, ArchiveArticle{FeedURL: reference.feedURL, Article: article})
	}
	return result, nil
}

func (s *Store) FeedByURL(ctx context.Context, rawURL string) (Feed, error) {
	var id int64
	if err := s.db.QueryRowContext(
		ctx, "SELECT id FROM feeds WHERE url=?", strings.TrimSpace(rawURL),
	).Scan(&id); err != nil {
		return Feed{}, err
	}
	return s.Feed(ctx, id)
}

func (s *Store) FindArticleForImport(
	ctx context.Context,
	feedID int64,
	externalID string,
	rawURL string,
) (int64, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, `
		SELECT id FROM articles
		WHERE feed_id=? AND (
			(NULLIF(?, '') IS NOT NULL AND external_id=?) OR
			(NULLIF(?, '') IS NOT NULL AND url=?)
		)
		ORDER BY CASE WHEN external_id=? THEN 0 ELSE 1 END
		LIMIT 1
	`, feedID, externalID, externalID, rawURL, rawURL, externalID).Scan(&id)
	return id, err
}

func (s *Store) RestoreArticleState(
	ctx context.Context,
	articleID int64,
	readAt *int64,
	starredAt *int64,
	archivedAt *int64,
	labelIDs []int64,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `
		UPDATE articles
		SET read_at=?, starred_at=?, archived_at=?, updated_at=?
		WHERE id=?
	`, readAt, starredAt, archivedAt, nowMS(), articleID)
	if err != nil {
		return err
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		return sql.ErrNoRows
	}
	if _, err := tx.ExecContext(
		ctx, "DELETE FROM article_labels WHERE article_id=?", articleID,
	); err != nil {
		return err
	}
	for _, labelID := range uniqueIDs(labelIDs) {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO article_labels(article_id, label_id) VALUES (?, ?)",
			articleID, labelID,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) EnsureLabel(ctx context.Context, name, color string) (Label, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Label{}, errors.New("label name is required")
	}
	var existing Label
	err := s.db.QueryRowContext(ctx,
		"SELECT id, name, color FROM labels WHERE name=? COLLATE NOCASE", name,
	).Scan(&existing.ID, &existing.Name, &existing.Color)
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Label{}, err
	}
	return s.CreateLabel(ctx, name, color)
}
