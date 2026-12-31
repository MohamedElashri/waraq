package store

import (
	"context"
	"errors"
)

// SaveReader rejects delayed responses if the article was evicted or its
// original URL changed while extraction was in flight.
func (s *DB) SaveReader(ctx context.Context, account int64, id, original, html, text string) error {
	if original == "" || html == "" || text == "" {
		return errors.New("incomplete reader content")
	}
	result, err := s.db.ExecContext(ctx, `UPDATE articles SET reader_html=?,reader_text=?
		WHERE account=? AND id=? AND url=?`, html, text, account, id, original)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("reader article changed or missing")
	}
	return nil
}

// SetReaderFeed keeps page requests independent of image permissions.
func (s *DB) SetReaderFeed(account int64, feed string, allow bool) error {
	if feed == "" {
		return errors.New("missing feed ID")
	}
	query := "DELETE FROM reader_feeds WHERE account=? AND feed=?"
	if allow {
		query = "INSERT INTO reader_feeds(account,feed) VALUES(?,?) ON CONFLICT DO NOTHING"
	}
	_, err := s.db.Exec(query, account, feed)
	return err
}
