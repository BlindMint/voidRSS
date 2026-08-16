package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

func (s *Store) Folders(ctx context.Context) ([]Folder, error) {
	rows, err := s.db.QueryContext(ctx, `
		WITH RECURSIVE folder_tree(ancestor_id, descendant_id) AS (
			SELECT id, id FROM folders
			UNION ALL
			SELECT ft.ancestor_id, f.id
			FROM folder_tree ft
			JOIN folders f ON f.parent_id=ft.descendant_id
		)
		SELECT f.id, f.parent_id, f.name, f.position,
			count(DISTINCT CASE WHEN a.read_at IS NULL THEN a.id END)
		FROM folders f
		LEFT JOIN folder_tree ft ON ft.ancestor_id=f.id
		LEFT JOIN feed_folders ff ON ff.folder_id=ft.descendant_id
		LEFT JOIN articles a ON a.feed_id = ff.feed_id
		GROUP BY f.id
		ORDER BY f.position, f.name COLLATE NOCASE
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]Folder, 0)
	for rows.Next() {
		var item Folder
		var parent sql.NullInt64
		if err := rows.Scan(&item.ID, &parent, &item.Name, &item.Position, &item.Unread); err != nil {
			return nil, err
		}
		if parent.Valid {
			item.ParentID = &parent.Int64
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (s *Store) CreateFolder(ctx context.Context, name string, parentID *int64) (Folder, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 120 {
		return Folder{}, errors.New("folder name must be between 1 and 120 characters")
	}
	now := nowMS()
	result, err := s.db.ExecContext(ctx, `
		INSERT INTO folders(parent_id, name, position, created_at, updated_at)
		VALUES (?, ?, COALESCE((SELECT max(position) + 1 FROM folders WHERE parent_id IS ?), 0), ?, ?)
	`, parentID, name, parentID, now, now)
	if err != nil {
		return Folder{}, fmt.Errorf("create folder: %w", err)
	}
	id, _ := result.LastInsertId()
	return Folder{ID: id, ParentID: parentID, Name: name}, nil
}

func (s *Store) UpdateFolder(ctx context.Context, id int64, name string, parentID *int64) error {
	if parentID != nil && *parentID == id {
		return errors.New("a folder cannot contain itself")
	}
	if parentID != nil {
		var cycle int
		err := s.db.QueryRowContext(ctx, `
			WITH RECURSIVE descendants(id) AS (
				SELECT id FROM folders WHERE parent_id=?
				UNION ALL
				SELECT f.id
				FROM folders f
				JOIN descendants d ON f.parent_id=d.id
			)
			SELECT EXISTS(SELECT 1 FROM descendants WHERE id=?)
		`, id, *parentID).Scan(&cycle)
		if err != nil {
			return err
		}
		if cycle == 1 {
			return errors.New("a folder cannot be moved inside one of its children")
		}
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 120 {
		return errors.New("folder name must be between 1 and 120 characters")
	}
	result, err := s.db.ExecContext(ctx,
		"UPDATE folders SET name=?, parent_id=?, updated_at=? WHERE id=?",
		name, parentID, nowMS(), id,
	)
	if err != nil {
		return err
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) DeleteFolder(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var parentID sql.NullInt64
	if err := tx.QueryRowContext(ctx,
		"SELECT parent_id FROM folders WHERE id=?", id,
	).Scan(&parentID); err != nil {
		return err
	}
	var parent any
	if parentID.Valid {
		parent = parentID.Int64
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE folders SET parent_id=?, updated_at=? WHERE parent_id=?",
		parent, nowMS(), id,
	); err != nil {
		return fmt.Errorf("reparent child folders: %w", err)
	}
	result, err := tx.ExecContext(ctx, "DELETE FROM folders WHERE id=?", id)
	if err != nil {
		return err
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		return sql.ErrNoRows
	}
	return tx.Commit()
}

func (s *Store) FolderAndDescendantIDs(ctx context.Context, id int64) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `
		WITH RECURSIVE descendants(id) AS (
			SELECT id FROM folders WHERE id=?
			UNION ALL
			SELECT f.id
			FROM folders f
			JOIN descendants d ON f.parent_id=d.id
		)
		SELECT id FROM descendants
	`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]int64, 0)
	for rows.Next() {
		var descendantID int64
		if err := rows.Scan(&descendantID); err != nil {
			return nil, err
		}
		result = append(result, descendantID)
	}
	return result, rows.Err()
}

func (s *Store) Feeds(ctx context.Context) ([]Feed, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT f.id, f.url, f.self_url, f.site_url, f.title, f.description, f.icon_url,
			f.enabled, f.hide_from_all, f.etag, f.last_modified, f.last_checked_at, f.last_success_at,
			f.next_fetch_at, f.consecutive_failures, f.last_error,
			f.refresh_interval_seconds, f.extraction_mode,
			count(DISTINCT CASE WHEN a.read_at IS NULL THEN a.id END)
		FROM feeds f
		LEFT JOIN articles a ON a.feed_id = f.id
		GROUP BY f.id
		ORDER BY f.title COLLATE NOCASE, f.id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]Feed, 0)
	for rows.Next() {
		item, err := scanFeed(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range result {
		result[i].FolderIDs, err = s.feedFolderIDs(ctx, result[i].ID)
		if err != nil {
			return nil, err
		}
		result[i].WebFeed, err = s.webFeedDefinition(ctx, result[i].ID)
		if err != nil {
			return nil, err
		}
	}
	return result, nil
}

type rowScanner interface {
	Scan(...any) error
}

func scanFeed(row rowScanner) (Feed, error) {
	var item Feed
	var enabled, hideFromAll int
	var checked, success sql.NullInt64
	err := row.Scan(
		&item.ID, &item.URL, &item.SelfURL, &item.SiteURL, &item.Title,
		&item.Description, &item.IconURL, &enabled, &hideFromAll, &item.ETag, &item.LastModified,
		&checked, &success, &item.NextFetchAt, &item.ConsecutiveFailures,
		&item.LastError, &item.RefreshIntervalSeconds, &item.ExtractionMode, &item.Unread,
	)
	item.Enabled = enabled == 1
	item.HideFromAll = hideFromAll == 1
	if checked.Valid {
		item.LastCheckedAt = &checked.Int64
	}
	if success.Valid {
		item.LastSuccessAt = &success.Int64
	}
	return item, err
}

func (s *Store) Feed(ctx context.Context, id int64) (Feed, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT f.id, f.url, f.self_url, f.site_url, f.title, f.description, f.icon_url,
			f.enabled, f.hide_from_all, f.etag, f.last_modified, f.last_checked_at, f.last_success_at,
			f.next_fetch_at, f.consecutive_failures, f.last_error,
			f.refresh_interval_seconds, f.extraction_mode,
			(SELECT count(*) FROM articles a WHERE a.feed_id=f.id AND a.read_at IS NULL)
		FROM feeds f WHERE f.id=?
	`, id)
	item, err := scanFeed(row)
	if err != nil {
		return Feed{}, err
	}
	item.FolderIDs, err = s.feedFolderIDs(ctx, id)
	if err == nil {
		item.WebFeed, err = s.webFeedDefinition(ctx, id)
	}
	return item, err
}

func (s *Store) CreateFeed(ctx context.Context, rawURL, title string, folderIDs []int64) (Feed, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" || len(rawURL) > 4096 {
		return Feed{}, errors.New("feed URL is required")
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = rawURL
	}
	now := nowMS()
	result, err := s.db.ExecContext(ctx, `
		INSERT INTO feeds(url, title, next_fetch_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?)
	`, rawURL, title, now, now, now)
	if err != nil {
		return Feed{}, fmt.Errorf("create feed: %w", err)
	}
	id, _ := result.LastInsertId()
	if err := s.SetFeedFolders(ctx, id, folderIDs); err != nil {
		return Feed{}, err
	}
	return s.Feed(ctx, id)
}

func (s *Store) UpdateFeed(ctx context.Context, id int64, title string, enabled bool,
	hideFromAll bool, refreshInterval int, extractionMode string, folderIDs []int64,
) error {
	title = strings.TrimSpace(title)
	if title == "" || len(title) > 240 {
		return errors.New("feed title must be between 1 and 240 characters")
	}
	if refreshInterval < 300 || refreshInterval > 86400 {
		return errors.New("refresh interval must be between 300 and 86400 seconds")
	}
	if extractionMode != "inherit" && extractionMode != "smart" &&
		extractionMode != "manual" && extractionMode != "always" &&
		extractionMode != "never" {
		return errors.New("invalid extraction mode")
	}
	enabledInt := 0
	if enabled {
		enabledInt = 1
	}
	hideInt := 0
	if hideFromAll {
		hideInt = 1
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `
		UPDATE feeds SET title=?, enabled=?, hide_from_all=?, refresh_interval_seconds=?,
			extraction_mode=?, updated_at=? WHERE id=?
	`, title, enabledInt, hideInt, refreshInterval, extractionMode, nowMS(), id)
	if err != nil {
		return err
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		return sql.ErrNoRows
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM feed_folders WHERE feed_id=?", id); err != nil {
		return err
	}
	for _, folderID := range uniqueIDs(folderIDs) {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO feed_folders(feed_id, folder_id) VALUES (?, ?)", id, folderID,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) DeleteFeed(ctx context.Context, id int64) error {
	result, err := s.db.ExecContext(ctx, "DELETE FROM feeds WHERE id=?", id)
	if err != nil {
		return err
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) SetFeedFolders(ctx context.Context, feedID int64, folderIDs []int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "DELETE FROM feed_folders WHERE feed_id=?", feedID); err != nil {
		return err
	}
	for _, folderID := range uniqueIDs(folderIDs) {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO feed_folders(feed_id, folder_id) VALUES (?, ?)", feedID, folderID,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) BulkUpdateFeedFolders(
	ctx context.Context,
	feedIDs []int64,
	action string,
	folderID int64,
	fromFolderID int64,
) error {
	ids := uniqueIDs(feedIDs)
	if len(ids) == 0 {
		return errors.New("at least one feed is required")
	}
	if folderID <= 0 {
		return errors.New("a target folder is required")
	}
	if action != "add" && action != "remove" && action != "move" {
		return errors.New("invalid folder membership action")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, feedID := range ids {
		switch action {
		case "add":
			_, err = tx.ExecContext(ctx, `
				INSERT INTO feed_folders(feed_id, folder_id)
				VALUES (?, ?)
				ON CONFLICT(feed_id, folder_id) DO NOTHING
			`, feedID, folderID)
		case "remove":
			_, err = tx.ExecContext(ctx,
				"DELETE FROM feed_folders WHERE feed_id=? AND folder_id=?",
				feedID, folderID,
			)
		case "move":
			if fromFolderID > 0 {
				if _, err = tx.ExecContext(ctx,
					"DELETE FROM feed_folders WHERE feed_id=? AND folder_id=?",
					feedID, fromFolderID,
				); err != nil {
					return err
				}
			}
			_, err = tx.ExecContext(ctx, `
				INSERT INTO feed_folders(feed_id, folder_id)
				VALUES (?, ?)
				ON CONFLICT(feed_id, folder_id) DO NOTHING
			`, feedID, folderID)
		}
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) BulkSetFeedsEnabled(ctx context.Context, feedIDs []int64, enabled bool) error {
	ids := uniqueIDs(feedIDs)
	if len(ids) == 0 {
		return errors.New("at least one feed is required")
	}
	enabledValue := 0
	if enabled {
		enabledValue = 1
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, feedID := range ids {
		if _, err := tx.ExecContext(ctx,
			"UPDATE feeds SET enabled=?, updated_at=? WHERE id=?",
			enabledValue, nowMS(), feedID,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) BulkSetFeedsHideFromAll(ctx context.Context, feedIDs []int64, hide bool) error {
	ids := uniqueIDs(feedIDs)
	if len(ids) == 0 {
		return errors.New("at least one feed is required")
	}
	hideValue := 0
	if hide {
		hideValue = 1
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, feedID := range ids {
		if _, err := tx.ExecContext(ctx,
			"UPDATE feeds SET hide_from_all=?, updated_at=? WHERE id=?",
			hideValue, nowMS(), feedID,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) ReorderFolders(ctx context.Context, parentID *int64, folderIDs []int64) error {
	ids := uniqueIDs(folderIDs)
	if len(ids) == 0 {
		return errors.New("at least one folder is required")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for position, folderID := range ids {
		result, err := tx.ExecContext(ctx, `
			UPDATE folders
			SET position=?, updated_at=?
			WHERE id=? AND parent_id IS ?
		`, position, nowMS(), folderID, parentID)
		if err != nil {
			return err
		}
		if rows, _ := result.RowsAffected(); rows == 0 {
			return errors.New("folder order contains an item outside the selected parent")
		}
	}
	return tx.Commit()
}

func (s *Store) MergeFeedFoldersByURL(
	ctx context.Context,
	rawURL string,
	folderIDs []int64,
) (bool, error) {
	var feedID int64
	if err := s.db.QueryRowContext(ctx,
		"SELECT id FROM feeds WHERE url=?", strings.TrimSpace(rawURL),
	).Scan(&feedID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	for _, folderID := range uniqueIDs(folderIDs) {
		if _, err := s.db.ExecContext(ctx, `
			INSERT INTO feed_folders(feed_id, folder_id)
			VALUES (?, ?)
			ON CONFLICT(feed_id, folder_id) DO NOTHING
		`, feedID, folderID); err != nil {
			return true, err
		}
	}
	return true, nil
}

func (s *Store) feedFolderIDs(ctx context.Context, feedID int64) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT folder_id FROM feed_folders WHERE feed_id=? ORDER BY folder_id", feedID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		result = append(result, id)
	}
	return result, rows.Err()
}

func (s *Store) Labels(ctx context.Context) ([]Label, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, name, color FROM labels ORDER BY name COLLATE NOCASE")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]Label, 0)
	for rows.Next() {
		var item Label
		if err := rows.Scan(&item.ID, &item.Name, &item.Color); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (s *Store) SourceTags(ctx context.Context) ([]SourceTag, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT t.id, t.name
		FROM source_tags t
		WHERE EXISTS (
			SELECT 1 FROM article_source_tags ast WHERE ast.tag_id=t.id
		)
		ORDER BY t.name COLLATE NOCASE
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]SourceTag, 0)
	for rows.Next() {
		var item SourceTag
		if err := rows.Scan(&item.ID, &item.Name); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

// SourceTagFacets returns tags present on articles matching the view scope, with counts.
// Active tag filters are intentionally ignored so users can still pick additional tags.
func (s *Store) SourceTagFacets(ctx context.Context, query TagFacetQuery) ([]SourceTagFacet, error) {
	joins, where, args := articleScopeClauses(query.FeedID, query.FolderID, query.LabelID, query.Status, query.Search)
	whereSQL := ""
	if len(where) > 0 {
		whereSQL = "WHERE " + strings.Join(where, " AND ")
	}
	statement := fmt.Sprintf(`
		SELECT t.id, t.name, COUNT(DISTINCT a.id)
		FROM articles a
		JOIN feeds f ON f.id=a.feed_id
		JOIN article_source_tags ast ON ast.article_id=a.id
		JOIN source_tags t ON t.id=ast.tag_id
		%s
		%s
		GROUP BY t.id, t.name
		ORDER BY t.name COLLATE NOCASE
	`, strings.Join(joins, "\n"), whereSQL)
	rows, err := s.db.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]SourceTagFacet, 0)
	for rows.Next() {
		var item SourceTagFacet
		if err := rows.Scan(&item.ID, &item.Name, &item.Count); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (s *Store) CreateLabel(ctx context.Context, name, color string) (Label, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 80 {
		return Label{}, errors.New("label name must be between 1 and 80 characters")
	}
	now := nowMS()
	result, err := s.db.ExecContext(ctx,
		"INSERT INTO labels(name, color, created_at, updated_at) VALUES (?, ?, ?, ?)",
		name, color, now, now,
	)
	if err != nil {
		return Label{}, err
	}
	id, _ := result.LastInsertId()
	return Label{ID: id, Name: name, Color: color}, nil
}

func (s *Store) DeleteLabel(ctx context.Context, id int64) error {
	result, err := s.db.ExecContext(ctx, "DELETE FROM labels WHERE id=?", id)
	if err != nil {
		return err
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func uniqueIDs(values []int64) []int64 {
	seen := make(map[int64]struct{}, len(values))
	result := make([]int64, 0, len(values))
	for _, value := range values {
		if value <= 0 {
			continue
		}
		if _, exists := seen[value]; !exists {
			seen[value] = struct{}{}
			result = append(result, value)
		}
	}
	return result
}
