package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

type cleanupSettings struct {
	Enabled            bool `json:"enabled"`
	MaxAgeDays         int  `json:"maxAgeDays"`
	MaxArticlesPerFeed int  `json:"maxArticlesPerFeed"`
	ProtectUnread      bool `json:"protectUnread"`
	ProtectStarred     bool `json:"protectStarred"`
	ProtectLabelled    bool `json:"protectLabelled"`
}

func (s *Store) CleanupPreview(ctx context.Context) (CleanupReport, error) {
	config, err := s.cleanupConfig(ctx)
	if err != nil {
		return CleanupReport{}, err
	}
	query, args := cleanupCandidateQuery(config, false)
	var report CleanupReport
	report.Enabled = config.Enabled
	report.MaxAgeDays = config.MaxAgeDays
	report.MaxArticlesPerFeed = config.MaxArticlesPerFeed
	report.ProtectedUnread = config.ProtectUnread
	report.ProtectedStarred = config.ProtectStarred
	report.ProtectedLabelled = config.ProtectLabelled
	err = s.db.QueryRowContext(ctx, query, args...).Scan(
		&report.CandidateArticles, &report.EstimatedBytes, &report.OldestCandidateAt,
	)
	return report, err
}

func (s *Store) RunCleanup(ctx context.Context) (int64, error) {
	config, err := s.cleanupConfig(ctx)
	if err != nil {
		return 0, err
	}
	if !config.Enabled {
		return 0, fmt.Errorf("automatic cleanup is disabled in settings")
	}
	query, args := cleanupCandidateQuery(config, true)
	result, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	deleted, err := result.RowsAffected()
	if err == nil && deleted > 0 {
		_, _ = s.db.ExecContext(ctx, "PRAGMA incremental_vacuum(1000)")
	}
	return deleted, err
}

func (s *Store) cleanupConfig(ctx context.Context) (cleanupSettings, error) {
	var raw string
	if err := s.db.QueryRowContext(ctx,
		"SELECT value FROM settings WHERE key='cleanup'").Scan(&raw); err != nil {
		return cleanupSettings{}, err
	}
	var result cleanupSettings
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return cleanupSettings{}, err
	}
	if result.MaxAgeDays < 1 {
		result.MaxAgeDays = 180
	}
	if result.MaxArticlesPerFeed < 1 {
		result.MaxArticlesPerFeed = 2000
	}
	return result, nil
}

func cleanupCandidateQuery(config cleanupSettings, deleteRows bool) (string, []any) {
	protections := ""
	if config.ProtectUnread {
		protections += " AND read_at IS NOT NULL"
	}
	if config.ProtectStarred {
		protections += " AND starred_at IS NULL"
	}
	if config.ProtectLabelled {
		protections += " AND NOT EXISTS (SELECT 1 FROM article_labels al WHERE al.article_id=ranked.id)"
	}
	cutoff := time.Now().AddDate(0, 0, -config.MaxAgeDays).UnixMilli()
	cte := `
		WITH ranked AS (
			SELECT id, sort_at, read_at, starred_at,
				length(content_html)+length(extracted_html)+length(plain_text)+length(summary) AS bytes,
				row_number() OVER (PARTITION BY feed_id ORDER BY sort_at DESC, id DESC) AS feed_rank
			FROM articles
		), candidates AS (
			SELECT id, sort_at, bytes FROM ranked
			WHERE (sort_at < ? OR feed_rank > ?)` + protections + `
		)`
	if deleteRows {
		return cte + " DELETE FROM articles WHERE id IN (SELECT id FROM candidates)", []any{
			cutoff, config.MaxArticlesPerFeed,
		}
	}
	return cte + `
		SELECT count(*), COALESCE(sum(bytes), 0), COALESCE(min(sort_at), 0)
		FROM candidates
	`, []any{cutoff, config.MaxArticlesPerFeed}
}
