package store

import (
	"context"
	"database/sql"
	"math"
	"time"
)

func (s *Store) DueFeeds(ctx context.Context, limit int) ([]Feed, error) {
	if limit < 1 {
		limit = 1
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT f.id, f.url, f.self_url, f.site_url, f.title, f.description, f.icon_url,
			f.enabled, f.hide_from_all, f.etag, f.last_modified, f.last_checked_at, f.last_success_at,
			f.next_fetch_at, f.consecutive_failures, f.last_error,
			f.refresh_interval_seconds, f.extraction_mode,
			(SELECT count(*) FROM articles a WHERE a.feed_id=f.id AND a.read_at IS NULL)
		FROM feeds f
		WHERE f.enabled=1 AND f.next_fetch_at<=?
		ORDER BY f.next_fetch_at
		LIMIT ?
	`, nowMS(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]Feed, 0, limit)
	for rows.Next() {
		item, err := scanFeed(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (s *Store) ClaimFeed(ctx context.Context, id int64) (bool, error) {
	result, err := s.db.ExecContext(ctx, `
		UPDATE feeds SET next_fetch_at=?, updated_at=?
		WHERE id=? AND enabled=1 AND next_fetch_at<=?
	`, nowMS()+10*60*1000, nowMS(), id, nowMS())
	if err != nil {
		return false, err
	}
	rows, _ := result.RowsAffected()
	return rows == 1, nil
}

func (s *Store) CompleteFetch(ctx context.Context, feedID int64, result FeedFetchResult) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if result.Error == "" {
		_, err = tx.ExecContext(ctx, `
			UPDATE feeds SET
				self_url=CASE WHEN ?='' THEN self_url ELSE ? END,
				site_url=CASE WHEN ?='' THEN site_url ELSE ? END,
				title=CASE WHEN ?='' THEN title ELSE ? END,
				description=CASE WHEN ?='' THEN description ELSE ? END,
				icon_url=CASE WHEN ?='' THEN icon_url ELSE ? END,
				etag=?, last_modified=?, last_checked_at=?, last_success_at=?,
				next_fetch_at=?, consecutive_failures=0, last_error='', updated_at=?
			WHERE id=?
		`, result.SelfURL, result.SelfURL, result.SiteURL, result.SiteURL,
			result.Title, result.Title, result.Description, result.Description,
			result.IconURL, result.IconURL, result.ETag, result.LastModified,
			result.CheckedAt, result.CheckedAt, result.NextFetchAt, nowMS(), feedID)
	} else {
		var failures int
		_ = tx.QueryRowContext(ctx,
			"SELECT consecutive_failures FROM feeds WHERE id=?", feedID).Scan(&failures)
		delayMinutes := math.Min(1440, math.Pow(2, float64(failures))*15)
		next := time.Now().Add(time.Duration(delayMinutes) * time.Minute).UnixMilli()
		_, err = tx.ExecContext(ctx, `
			UPDATE feeds SET last_checked_at=?, next_fetch_at=?,
				consecutive_failures=consecutive_failures+1, last_error=?, updated_at=?
			WHERE id=?
		`, result.CheckedAt, next, result.Error, nowMS(), feedID)
	}
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO fetch_log(
			feed_id, started_at, duration_ms, status_code, bytes,
			new_articles, updated_articles, error
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, feedID, result.CheckedAt-result.DurationMS, result.DurationMS, result.StatusCode,
		result.Bytes, result.NewArticles, result.Updated, result.Error)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ScheduleFeedNow(ctx context.Context, id int64) error {
	result, err := s.db.ExecContext(ctx,
		"UPDATE feeds SET next_fetch_at=?, updated_at=? WHERE id=?", nowMS(), nowMS(), id,
	)
	if err != nil {
		return err
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		return sql.ErrNoRows
	}
	return nil
}
