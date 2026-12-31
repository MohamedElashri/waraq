package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
)

const (
	imageBytes = 100 << 20
	imageLimit = 2048
)

// Image only checks the local cache. A miss returns nil, nil.
func (s *DB) Image(ctx context.Context, account int64, rawURL string) ([]byte, error) {
	key := sha256.Sum256([]byte(rawURL))
	var data []byte
	err := s.db.QueryRowContext(ctx, "SELECT data FROM images WHERE account=? AND url_hash=?", account, key[:]).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return data, err
}

func (s *DB) SaveImage(ctx context.Context, account int64, rawURL string, data []byte) (err error) {
	if rawURL == "" || len(data) == 0 || len(data) > imageBytes {
		return errors.New("invalid image cache entry")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollback(tx, &err)
	key := sha256.Sum256([]byte(rawURL))
	if _, err = tx.ExecContext(ctx, "INSERT OR REPLACE INTO images(account,url_hash,data) VALUES(?,?,?)", account, key[:], data); err != nil {
		return err
	}
	// Replacements receive a fresh sequence number. Keep the newest prefix
	// that fits both limits across accounts, without reading blobs into Go.
	_, err = tx.ExecContext(ctx, `DELETE FROM images WHERE seq IN (
		SELECT seq FROM (
			SELECT seq, row_number() OVER newest AS position, sum(length(data)) OVER newest AS bytes
			FROM images WINDOW newest AS (ORDER BY seq DESC)
		) WHERE position > ? OR bytes > ?
	)`, imageLimit, imageBytes)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// ClearImages removes cached images for all accounts, keeping feed permissions.
func (s *DB) ClearImages(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM images")
	return err
}

// Feed rows are replaced on every refresh, so grants are stored separately.
func (s *DB) SetImageFeed(account int64, feed string, allow bool) error {
	if feed == "" {
		return errors.New("missing feed ID")
	}
	query := "DELETE FROM image_feeds WHERE account=? AND feed=?"
	if allow {
		query = "INSERT INTO image_feeds(account,feed) VALUES(?,?) ON CONFLICT DO NOTHING"
	}
	_, err := s.db.Exec(query, account, feed)
	return err
}
