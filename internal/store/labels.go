package store

import (
	"context"
	"database/sql"
	"encoding/json"

	"waraq/internal/freshrss"
)

// SaveArticleLabels caches the most recently verified FreshRSS label catalog
// and its memberships together for one account.
func (s *DB) SaveArticleLabels(ctx context.Context, account int64, labels freshrss.ArticleLabels) error {
	data, err := json.Marshal(labels)
	if err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, "UPDATE accounts SET article_labels=? WHERE id=?", string(data), account)
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err != nil {
		return err
	} else if changed != 1 {
		return sql.ErrNoRows
	}
	return nil
}
