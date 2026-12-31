package store

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"time"
)

// HistoryLimit applies to read articles only. Zero keeps all history.
type HistoryLimit struct{ Count, Days int }

func (h HistoryLimit) valid() bool {
	// Match the Qt spin box range and guard AddDate against overflow.
	return h.Count >= 0 && h.Count <= math.MaxInt32 && h.Days >= 0 && h.Days <= math.MaxInt32 &&
		(h.Count == 0 || h.Days == 0)
}

// Cutoff includes today, so a one-day limit starts at local midnight.
func (h HistoryLimit) Cutoff(now time.Time) int64 {
	if !h.valid() || h.Days == 0 {
		return 0
	}
	y, m, d := now.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, now.Location()).AddDate(0, 0, 1-h.Days).Unix()
}

// SetHistoryLimit can run before sign-in. Preserve all other shared settings.
func (s *DB) SetHistoryLimit(ctx context.Context, limit HistoryLimit) error {
	if !limit.valid() {
		return errors.New("invalid history limit")
	}
	_, err := s.db.ExecContext(ctx, `UPDATE settings SET layout=json_set(layout,
		'$.History', json_object('Count', ?, 'Days', ?))`, limit.Count, limit.Days)
	return err
}

// Trim uses the same transaction for the setting and removal. Protected
// articles are excluded before counting, even when a pending edit marks one read.
func (s *DB) Trim(ctx context.Context, id int64) (err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollback(tx, &err)
	var raw []byte
	if err = tx.QueryRowContext(ctx, "SELECT layout FROM settings").Scan(&raw); err != nil {
		return err
	}
	var layout sharedLayout
	if err = json.Unmarshal(raw, &layout); err != nil {
		return err
	}
	h := layout.History
	if !h.valid() || h == (HistoryLimit{}) {
		return tx.Commit()
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM articles WHERE account=? AND id IN (
		SELECT id FROM articles a WHERE account=? AND is_read=1 AND starred=0 AND read_later=0
		AND NOT EXISTS (SELECT 1 FROM edits e WHERE e.account=a.account AND e.article=a.id)
		AND (? OR (published>0 AND published<?))
		ORDER BY published DESC,id DESC LIMIT -1 OFFSET ?)`, id, id, h.Count > 0, h.Cutoff(time.Now()), h.Count)
	if err != nil {
		return err
	}
	// Returning to unlimited history must fetch any discarded articles.
	if _, err = tx.ExecContext(ctx, `UPDATE accounts SET view=json_remove(view, '$.FullHistoryHead') WHERE id=?`, id); err != nil {
		return err
	}
	return tx.Commit()
}
