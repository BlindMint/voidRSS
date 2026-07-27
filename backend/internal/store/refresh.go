package store

import (
	"context"
	"database/sql"
	"errors"
)

func (s *Store) CreateRefreshOperation(
	ctx context.Context,
	id string,
	scope string,
	feedIDs []int64,
) (RefreshOperation, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	feedIDs = uniqueIDs(feedIDs)
	now := nowMS()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return RefreshOperation{}, err
	}
	defer tx.Rollback()
	status := "running"
	if len(feedIDs) == 0 {
		status = "complete"
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO refresh_operations(
			id, scope, status, total, completed, succeeded, failed, created_at, updated_at
		) VALUES (?, ?, ?, ?, 0, 0, 0, ?, ?)
	`, id, scope, status, len(feedIDs), now, now); err != nil {
		return RefreshOperation{}, err
	}
	for _, feedID := range feedIDs {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO refresh_operation_feeds(operation_id, feed_id)
			VALUES (?, ?)
		`, id, feedID); err != nil {
			return RefreshOperation{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return RefreshOperation{}, err
	}
	return s.RefreshOperation(ctx, id)
}

func (s *Store) RefreshOperation(ctx context.Context, id string) (RefreshOperation, error) {
	var item RefreshOperation
	err := s.db.QueryRowContext(ctx, `
		SELECT id, scope, status, total, completed, succeeded, failed, created_at, updated_at
		FROM refresh_operations
		WHERE id=?
	`, id).Scan(
		&item.ID, &item.Scope, &item.Status, &item.Total, &item.Completed,
		&item.Succeeded, &item.Failed, &item.CreatedAt, &item.UpdatedAt,
	)
	return item, err
}

func (s *Store) CompleteRefreshFeed(
	ctx context.Context,
	operationID string,
	feedID int64,
	fetchErr error,
) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	status := "complete"
	errorText := ""
	succeeded, failed := 1, 0
	if fetchErr != nil {
		status = "failed"
		errorText = fetchErr.Error()
		succeeded, failed = 0, 1
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE refresh_operation_feeds
		SET status=?, error=?
		WHERE operation_id=? AND feed_id=? AND status='pending'
	`, status, errorText, operationID, feedID)
	if err != nil {
		return err
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE refresh_operations
		SET completed=completed+1, succeeded=succeeded+?, failed=failed+?, updated_at=?
		WHERE id=?
	`, succeeded, failed, nowMS(), operationID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE refresh_operations
		SET status='complete', updated_at=?
		WHERE id=? AND completed>=total
	`, nowMS(), operationID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) LatestActiveRefresh(ctx context.Context) (RefreshOperation, error) {
	var id string
	err := s.db.QueryRowContext(ctx, `
		SELECT id
		FROM refresh_operations
		WHERE status='running'
		ORDER BY created_at DESC
		LIMIT 1
	`).Scan(&id)
	if err != nil {
		return RefreshOperation{}, err
	}
	return s.RefreshOperation(ctx, id)
}

func (s *Store) ActiveRefreshByScope(
	ctx context.Context,
	scope string,
) (RefreshOperation, error) {
	var id string
	err := s.db.QueryRowContext(ctx, `
		SELECT id
		FROM refresh_operations
		WHERE status='running' AND scope=?
		ORDER BY created_at DESC
		LIMIT 1
	`, scope).Scan(&id)
	if err != nil {
		return RefreshOperation{}, err
	}
	return s.RefreshOperation(ctx, id)
}

func (s *Store) ActiveRefreshFeedIDs(ctx context.Context) (map[int64]struct{}, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT rof.feed_id
		FROM refresh_operation_feeds rof
		JOIN refresh_operations ro ON ro.id=rof.operation_id
		WHERE ro.status='running' AND rof.status='pending'
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[int64]struct{})
	for rows.Next() {
		var feedID int64
		if err := rows.Scan(&feedID); err != nil {
			return nil, err
		}
		result[feedID] = struct{}{}
	}
	return result, rows.Err()
}

func IsNoRefreshOperation(err error) bool {
	return errors.Is(err, sql.ErrNoRows)
}

func (s *Store) FinishInterruptedRefreshes(ctx context.Context) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_, err := s.db.ExecContext(ctx, `
		UPDATE refresh_operations
		SET status='complete',
			failed=failed+(total-completed),
			completed=total,
			updated_at=?
		WHERE status='running'
	`, nowMS())
	return err
}
