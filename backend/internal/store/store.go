package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"

	"voidrss/db/migrations"
)

type Store struct {
	db      *sql.DB
	path    string
	writeMu sync.Mutex
}

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, fmt.Errorf("create database directory: %w", err)
	}
	dsn := "file:" + filepath.ToSlash(path) +
		"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)" +
		"&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)&_txlock=immediate"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(4)
	db.SetConnMaxLifetime(time.Hour)

	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	goose.SetBaseFS(migrations.Files)
	if err := goose.SetDialect("sqlite3"); err != nil {
		db.Close()
		return nil, fmt.Errorf("set migration dialect: %w", err)
	}
	if err := goose.Up(db, "."); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate database: %w", err)
	}
	return &Store{db: db, path: path}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) Doctor(ctx context.Context) (string, error) {
	var integrity string
	if err := s.db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&integrity); err != nil {
		return "", err
	}
	version, err := goose.GetDBVersion(s.db)
	if err != nil {
		return "", fmt.Errorf("read schema version: %w", err)
	}
	stats, err := s.Stats(ctx)
	if err != nil {
		return "", err
	}
	var pageCount, freelist int64
	_ = s.db.QueryRowContext(ctx, "PRAGMA page_count").Scan(&pageCount)
	_ = s.db.QueryRowContext(ctx, "PRAGMA freelist_count").Scan(&freelist)
	return fmt.Sprintf(
		"database: %s\nintegrity: %s\nschema: %d\nfeeds: %d\narticles: %d\nunread: %d\npages: %d\nfree pages: %d\n",
		s.path, integrity, version, stats.Feeds, stats.Articles, stats.Unread, pageCount, freelist,
	), nil
}

func (s *Store) Backup(ctx context.Context, output string) error {
	if err := os.MkdirAll(filepath.Dir(output), 0o750); err != nil {
		return fmt.Errorf("create backup directory: %w", err)
	}
	if _, err := os.Stat(output); err == nil {
		return fmt.Errorf("backup destination already exists: %s", output)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	escaped := strings.ReplaceAll(output, "'", "''")
	if _, err := s.db.ExecContext(ctx, "VACUUM INTO '"+escaped+"'"); err != nil {
		return fmt.Errorf("backup database: %w", err)
	}
	return nil
}

func (s *Store) Stats(ctx context.Context) (Stats, error) {
	var result Stats
	err := s.db.QueryRowContext(ctx, `
		SELECT
			(SELECT count(*) FROM feeds),
			(SELECT count(*) FROM articles),
			(SELECT count(*) FROM articles a
				JOIN feeds f ON f.id=a.feed_id
				WHERE a.read_at IS NULL AND f.hide_from_all=0),
			(SELECT count(*) FROM articles WHERE starred_at IS NOT NULL)
	`).Scan(&result.Feeds, &result.Articles, &result.Unread, &result.Starred)
	return result, err
}

func (s *Store) Settings(ctx context.Context) (map[string]any, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT key, value FROM settings ORDER BY key")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[string]any)
	for rows.Next() {
		var key, raw string
		if err := rows.Scan(&key, &raw); err != nil {
			return nil, err
		}
		var value any
		if err := json.Unmarshal([]byte(raw), &value); err != nil {
			return nil, fmt.Errorf("decode setting %s: %w", key, err)
		}
		result[key] = value
	}
	return result, rows.Err()
}

func (s *Store) PutSetting(ctx context.Context, key string, value any) error {
	if key != "appearance" && key != "reading" && key != "cleanup" {
		return errors.New("unknown settings group")
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO settings(key, value, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=excluded.updated_at
	`, key, string(encoded), nowMS())
	return err
}

func copyTo(dst io.Writer, src io.Reader) error {
	_, err := io.Copy(dst, src)
	return err
}

func nowMS() int64 {
	return time.Now().UnixMilli()
}
