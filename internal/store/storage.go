package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"

	"github.com/mattn/go-sqlite3"
)

type CacheUsage struct {
	ArticleBytes, ReaderBytes, ImageBytes, DatabaseBytes int64
}

// CacheUsage measures stored content across all accounts. DatabaseBytes
// includes the database and any WAL and shared-memory sidecar files.
func (s *DB) CacheUsage(ctx context.Context) (CacheUsage, error) {
	var usage CacheUsage
	var path string
	err := s.db.QueryRowContext(ctx, `SELECT
		coalesce(sum(length(CAST(html AS BLOB)) + length(CAST(body AS BLOB))), 0),
		coalesce(sum(length(CAST(reader_html AS BLOB)) + length(CAST(reader_text AS BLOB))), 0),
		(SELECT coalesce(sum(length(data)), 0) FROM images),
		(SELECT file FROM pragma_database_list WHERE name='main')
		FROM articles`).Scan(&usage.ArticleBytes, &usage.ReaderBytes, &usage.ImageBytes, &path)
	if err != nil {
		return CacheUsage{}, err
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		info, err := os.Stat(path + suffix)
		if suffix != "" && errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return CacheUsage{}, err
		}
		usage.DatabaseBytes += info.Size()
	}
	return usage, nil
}

var ErrStorageBusy = errors.New("the local database is in use")

// Compact reclaims space that SQLite already considers unused. Reserve the
// single pooled connection so app reads/writes cannot interleave with VACUUM
// and its checkpoints, which must each run outside a transaction.
func (s *DB) Compact(ctx context.Context) (err error) {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	if err := truncateWAL(ctx, conn); err != nil {
		return fmt.Errorf("checkpoint before compaction: %w", err)
	}
	if _, err := conn.ExecContext(ctx, "VACUUM"); err != nil {
		return fmt.Errorf("compact database: %w", storageError(err))
	}
	return truncateWAL(ctx, conn)
}

func truncateWAL(ctx context.Context, conn *sql.Conn) error {
	var busy, frames, written int
	if err := conn.QueryRowContext(ctx, "PRAGMA main.wal_checkpoint(TRUNCATE)").Scan(&busy, &frames, &written); err != nil {
		return storageError(err)
	}
	if busy != 0 {
		return ErrStorageBusy
	}
	return nil
}

func storageError(err error) error {
	var code sqlite3.Error
	if errors.As(err, &code) && (code.Code == sqlite3.ErrBusy || code.Code == sqlite3.ErrLocked) {
		return ErrStorageBusy
	}
	return err
}
