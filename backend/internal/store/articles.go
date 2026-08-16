package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

func (s *Store) ListArticles(ctx context.Context, query ArticleQuery) ([]Article, error) {
	if query.Limit < 1 || query.Limit > 200 {
		query.Limit = 50
	}
	joins, where, args := articleScopeClauses(query.FeedID, query.FolderID, query.LabelID, query.Status, query.Search)
	joins, where, args = appendTagFilters(joins, where, args, query.TagIDs, query.TagMode)

	direction := "DESC"
	cursorCompare := "<"
	if query.Sort == "oldest" {
		direction = "ASC"
		cursorCompare = ">"
	}
	if query.BeforeAt != 0 {
		where = append(where, fmt.Sprintf("(a.sort_at %s ? OR (a.sort_at=? AND a.id %s ?))",
			cursorCompare, cursorCompare))
		args = append(args, query.BeforeAt, query.BeforeAt, query.BeforeID)
	}
	whereSQL := ""
	if len(where) > 0 {
		whereSQL = "WHERE " + strings.Join(where, " AND ")
	}
	statement := fmt.Sprintf(`
		SELECT DISTINCT a.id, a.feed_id, f.title, f.icon_url,
			a.external_id, a.url, a.title, a.author,
			a.content_html, a.extracted_html, a.summary, a.thumbnail_url, a.published_at,
			a.sort_at, a.fetched_at, a.updated_at, a.read_at, a.starred_at, a.archived_at,
			a.extraction_status, a.reading_time_minutes
		FROM articles a
		JOIN feeds f ON f.id=a.feed_id
		%s
		%s
		ORDER BY a.sort_at %s, a.id %s
		LIMIT ?
	`, strings.Join(joins, "\n"), whereSQL, direction, direction)
	args = append(args, query.Limit)
	rows, err := s.db.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]Article, 0, query.Limit)
	for rows.Next() {
		item, err := scanArticle(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.hydrateArticleMetadata(ctx, result); err != nil {
		return nil, err
	}
	return result, nil
}

// articleScopeClauses builds shared feed/folder/label/status/search filters (no tag filters).
// Global "All articles" scopes (no feed/folder/label, not starred, no search) exclude feeds
// marked hide_from_all. Feed, folder, label, starred, and search scopes ignore the flag.
func articleScopeClauses(feedID, folderID, labelID int64, status, search string) (joins, where []string, args []any) {
	if folderID > 0 {
		joins = append(joins, "JOIN feed_folders qff ON qff.feed_id=a.feed_id")
		where = append(where, `qff.folder_id IN (
			WITH RECURSIVE descendants(id) AS (
				SELECT id FROM folders WHERE id=?
				UNION ALL
				SELECT f.id
				FROM folders f
				JOIN descendants d ON f.parent_id=d.id
			)
			SELECT id FROM descendants
		)`)
		args = append(args, folderID)
	} else if folderID < 0 {
		where = append(where, `NOT EXISTS (
			SELECT 1 FROM feed_folders qff WHERE qff.feed_id=a.feed_id
		)`)
	}
	if labelID > 0 {
		joins = append(joins, "JOIN article_labels qal ON qal.article_id=a.id")
		where = append(where, "qal.label_id=?")
		args = append(args, labelID)
	}
	if search != "" {
		joins = append(joins, "JOIN articles_fts fts ON fts.rowid=a.id")
		where = append(where, "articles_fts MATCH ?")
		args = append(args, search)
	}
	if feedID > 0 {
		where = append(where, "a.feed_id=?")
		args = append(args, feedID)
	}
	switch status {
	case "unread":
		where = append(where, "a.read_at IS NULL")
	case "read":
		where = append(where, "a.read_at IS NOT NULL")
	case "starred":
		where = append(where, "a.starred_at IS NOT NULL")
	case "archived":
		where = append(where, "a.archived_at IS NOT NULL")
	default:
		where = append(where, "a.archived_at IS NULL")
	}
	// Exclude muted feeds only from the unscoped "All" stream (including unread/read filters).
	if feedID == 0 && folderID == 0 && labelID == 0 && search == "" && status != "starred" {
		where = append(where, "f.hide_from_all=0")
	}
	return joins, where, args
}

func appendTagFilters(joins, where []string, args []any, tagIDs []int64, mode string) ([]string, []string, []any) {
	ids := uniqueIDs(tagIDs)
	if len(ids) == 0 {
		return joins, where, args
	}
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode != "all" && mode != "none" {
		mode = "any"
	}
	placeholders := strings.TrimRight(strings.Repeat("?,", len(ids)), ",")
	switch mode {
	case "all":
		where = append(where, fmt.Sprintf(`a.id IN (
			SELECT article_id FROM article_source_tags
			WHERE tag_id IN (%s)
			GROUP BY article_id
			HAVING COUNT(DISTINCT tag_id) = ?
		)`, placeholders))
		for _, id := range ids {
			args = append(args, id)
		}
		args = append(args, len(ids))
	case "none":
		where = append(where, fmt.Sprintf(`NOT EXISTS (
			SELECT 1 FROM article_source_tags astx
			WHERE astx.article_id=a.id AND astx.tag_id IN (%s)
		)`, placeholders))
		for _, id := range ids {
			args = append(args, id)
		}
	default: // any
		joins = append(joins, "JOIN article_source_tags qast ON qast.article_id=a.id")
		where = append(where, fmt.Sprintf("qast.tag_id IN (%s)", placeholders))
		for _, id := range ids {
			args = append(args, id)
		}
	}
	return joins, where, args
}

func scanArticle(row rowScanner) (Article, error) {
	var item Article
	var published, read, starred, archived sql.NullInt64
	err := row.Scan(
		&item.ID, &item.FeedID, &item.FeedTitle, &item.FeedIconURL, &item.ExternalID,
		&item.URL, &item.Title, &item.Author, &item.ContentHTML,
		&item.ExtractedHTML, &item.Summary, &item.ThumbnailURL, &published,
		&item.SortAt, &item.FetchedAt, &item.UpdatedAt, &read, &starred,
		&archived, &item.ExtractionStatus, &item.ReadingTimeMinutes,
	)
	if published.Valid {
		item.PublishedAt = &published.Int64
	}
	if read.Valid {
		item.ReadAt = &read.Int64
	}
	if starred.Valid {
		item.StarredAt = &starred.Int64
	}
	if archived.Valid {
		item.ArchivedAt = &archived.Int64
	}
	return item, err
}

func (s *Store) Article(ctx context.Context, id int64) (Article, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT a.id, a.feed_id, f.title, f.icon_url,
			a.external_id, a.url, a.title, a.author,
			a.content_html, a.extracted_html, a.summary, a.thumbnail_url, a.published_at,
			a.sort_at, a.fetched_at, a.updated_at, a.read_at, a.starred_at, a.archived_at,
			a.extraction_status, a.reading_time_minutes
		FROM articles a JOIN feeds f ON f.id=a.feed_id WHERE a.id=?
	`, id)
	item, err := scanArticle(row)
	if err != nil {
		return Article{}, err
	}
	items := []Article{item}
	if err := s.hydrateArticleMetadata(ctx, items); err != nil {
		return Article{}, err
	}
	return items[0], nil
}

func (s *Store) UpsertArticle(ctx context.Context, input ArticleInput) (UpsertResult, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return UpsertResult{}, err
	}
	defer tx.Rollback()

	var articleID int64
	var oldHash string
	err = tx.QueryRowContext(ctx,
		"SELECT id, content_hash FROM articles WHERE feed_id=? AND external_id=?",
		input.FeedID, input.ExternalID,
	).Scan(&articleID, &oldHash)
	if errors.Is(err, sql.ErrNoRows) {
		for _, alias := range input.Aliases {
			err = tx.QueryRowContext(ctx, `
				SELECT a.id, a.content_hash
				FROM article_aliases aa JOIN articles a ON a.id=aa.article_id
				WHERE aa.feed_id=? AND aa.alias=?
			`, input.FeedID, alias).Scan(&articleID, &oldHash)
			if err == nil {
				break
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return UpsertResult{}, err
			}
		}
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return UpsertResult{}, err
	}

	result := UpsertResult{ID: articleID}
	if articleID == 0 {
		inserted, err := tx.ExecContext(ctx, `
			INSERT INTO articles(
				feed_id, external_id, url, title, author, content_html, plain_text,
				summary, thumbnail_url, published_at, sort_at, fetched_at, updated_at,
				content_hash, reading_time_minutes
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, input.FeedID, input.ExternalID, input.URL, input.Title, input.Author,
			input.ContentHTML, input.PlainText, input.Summary, input.ThumbnailURL,
			input.PublishedAt, input.SortAt, input.FetchedAt, input.FetchedAt,
			input.ContentHash, input.ReadingTimeMinutes)
		if err != nil {
			return UpsertResult{}, err
		}
		articleID, _ = inserted.LastInsertId()
		result.ID = articleID
		result.Created = true
	} else if oldHash != input.ContentHash {
		_, err := tx.ExecContext(ctx, `
			UPDATE articles SET external_id=?, url=?, title=?, author=?, content_html=?,
				plain_text=?, summary=?, thumbnail_url=?, published_at=?, sort_at=?,
				fetched_at=?, updated_at=?, content_hash=?, reading_time_minutes=?,
				extracted_html='', extraction_status='none'
			WHERE id=?
		`, input.ExternalID, input.URL, input.Title, input.Author, input.ContentHTML,
			input.PlainText, input.Summary, input.ThumbnailURL, input.PublishedAt,
			input.SortAt, input.FetchedAt, input.FetchedAt, input.ContentHash,
			input.ReadingTimeMinutes, articleID)
		if err != nil {
			return UpsertResult{}, err
		}
		result.Updated = true
	}

	aliases := append(input.Aliases, input.ExternalID)
	if input.URL != "" {
		aliases = append(aliases, input.URL)
	}
	for _, alias := range uniqueStrings(aliases) {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO article_aliases(feed_id, alias, article_id) VALUES (?, ?, ?)
			ON CONFLICT(feed_id, alias) DO NOTHING
		`, input.FeedID, alias, articleID); err != nil {
			return UpsertResult{}, err
		}
	}
	if result.Created || result.Updated {
		if _, err := tx.ExecContext(ctx, "DELETE FROM enclosures WHERE article_id=?", articleID); err != nil {
			return UpsertResult{}, err
		}
		for _, enclosure := range input.Enclosures {
			if enclosure.URL == "" {
				continue
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO enclosures(article_id, url, mime_type, title, size_bytes)
				VALUES (?, ?, ?, ?, NULLIF(?, 0))
			`, articleID, enclosure.URL, enclosure.MIMEType, enclosure.Title, enclosure.Size); err != nil {
				return UpsertResult{}, err
			}
		}
		if _, err := tx.ExecContext(ctx,
			"DELETE FROM article_source_tags WHERE article_id=?", articleID,
		); err != nil {
			return UpsertResult{}, err
		}
		for _, tagName := range normalizeSourceTags(input.SourceTags) {
			normalized := strings.ToLower(tagName)
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO source_tags(name, normalized_name, created_at)
				VALUES (?, ?, ?)
				ON CONFLICT(normalized_name) DO NOTHING
			`, tagName, normalized, nowMS()); err != nil {
				return UpsertResult{}, err
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO article_source_tags(article_id, tag_id)
				SELECT ?, id FROM source_tags WHERE normalized_name=?
			`, articleID, normalized); err != nil {
				return UpsertResult{}, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return UpsertResult{}, err
	}
	return result, nil
}

func (s *Store) SetArticleState(ctx context.Context, id int64, field string, enabled bool) error {
	column := ""
	switch field {
	case "read":
		column = "read_at"
	case "starred":
		column = "starred_at"
	case "archived":
		column = "archived_at"
	default:
		return errors.New("invalid article state")
	}
	value := any(nil)
	if enabled {
		value = nowMS()
	}
	result, err := s.db.ExecContext(ctx,
		"UPDATE articles SET "+column+"=?, updated_at=? WHERE id=?", value, nowMS(), id,
	)
	if err != nil {
		return err
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) SetArticleLabels(ctx context.Context, articleID int64, labelIDs []int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "DELETE FROM article_labels WHERE article_id=?", articleID); err != nil {
		return err
	}
	for _, labelID := range uniqueIDs(labelIDs) {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO article_labels(article_id, label_id) VALUES (?, ?)", articleID, labelID,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) SetExtractedContent(
	ctx context.Context,
	articleID int64,
	contentHTML string,
	readingTimeMinutes int,
	status string,
) error {
	if status != "ready" && status != "failed" && status != "none" {
		return errors.New("invalid extraction status")
	}
	result, err := s.db.ExecContext(ctx, `
		UPDATE articles SET extracted_html=?, extraction_status=?,
			reading_time_minutes=CASE WHEN ?>0 THEN ? ELSE reading_time_minutes END,
			updated_at=?
		WHERE id=?
	`, contentHTML, status, readingTimeMinutes, readingTimeMinutes, nowMS(), articleID)
	if err != nil {
		return err
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) MarkAllRead(ctx context.Context, feedID, folderID int64, before int64) (int64, error) {
	where := []string{"read_at IS NULL"}
	args := make([]any, 0, 4)
	if before > 0 {
		where = append(where, "sort_at<=?")
		args = append(args, before)
	}
	if feedID > 0 {
		where = append(where, "feed_id=?")
		args = append(args, feedID)
	}
	if folderID > 0 {
		where = append(where, `feed_id IN (
			SELECT feed_id
			FROM feed_folders
			WHERE folder_id IN (
				WITH RECURSIVE descendants(id) AS (
					SELECT id FROM folders WHERE id=?
					UNION ALL
					SELECT f.id
					FROM folders f
					JOIN descendants d ON f.parent_id=d.id
				)
				SELECT id FROM descendants
			)
		)`)
		args = append(args, folderID)
	} else if folderID < 0 {
		where = append(where,
			"feed_id NOT IN (SELECT feed_id FROM feed_folders)")
	}
	// Mark-all-read on the global All stream should match ListArticles (skip hide_from_all).
	if feedID == 0 && folderID == 0 {
		where = append(where, `feed_id IN (SELECT id FROM feeds WHERE hide_from_all=0)`)
	}
	args = append([]any{nowMS(), nowMS()}, args...)
	result, err := s.db.ExecContext(ctx, `
		UPDATE articles SET read_at=?, updated_at=?
		WHERE `+strings.Join(where, " AND "), args...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func (s *Store) articleLabelIDs(ctx context.Context, articleID int64) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT label_id FROM article_labels WHERE article_id=? ORDER BY label_id", articleID,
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

func (s *Store) hydrateArticleMetadata(ctx context.Context, articles []Article) error {
	if len(articles) == 0 {
		return nil
	}
	byID := make(map[int64]*Article, len(articles))
	placeholders := make([]string, 0, len(articles))
	args := make([]any, 0, len(articles))
	for index := range articles {
		articles[index].LabelIDs = make([]int64, 0)
		articles[index].SourceTags = make([]SourceTag, 0)
		byID[articles[index].ID] = &articles[index]
		placeholders = append(placeholders, "?")
		args = append(args, articles[index].ID)
	}
	in := strings.Join(placeholders, ",")
	rows, err := s.db.QueryContext(ctx, `
		SELECT article_id, label_id
		FROM article_labels
		WHERE article_id IN (`+in+`)
		ORDER BY article_id, label_id
	`, args...)
	if err != nil {
		return err
	}
	for rows.Next() {
		var articleID, labelID int64
		if err := rows.Scan(&articleID, &labelID); err != nil {
			rows.Close()
			return err
		}
		if article := byID[articleID]; article != nil {
			article.LabelIDs = append(article.LabelIDs, labelID)
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	rows, err = s.db.QueryContext(ctx, `
		SELECT ast.article_id, t.id, t.name
		FROM article_source_tags ast
		JOIN source_tags t ON t.id=ast.tag_id
		WHERE ast.article_id IN (`+in+`)
		ORDER BY ast.article_id, t.name COLLATE NOCASE
	`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var articleID int64
		var tag SourceTag
		if err := rows.Scan(&articleID, &tag.ID, &tag.Name); err != nil {
			return err
		}
		if article := byID[articleID]; article != nil {
			article.SourceTags = append(article.SourceTags, tag)
		}
	}
	return rows.Err()
}

func normalizeSourceTags(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, min(len(values), 24))
	for _, value := range values {
		value = strings.Join(strings.Fields(value), " ")
		if value == "" {
			continue
		}
		runes := []rune(value)
		if len(runes) > 80 {
			value = string(runes[:80])
		}
		key := strings.ToLower(value)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, value)
		if len(result) == 24 {
			break
		}
	}
	return result
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, exists := seen[value]; !exists {
			seen[value] = struct{}{}
			result = append(result, value)
		}
	}
	return result
}
