package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"waraq/internal/freshrss"
	"waraq/internal/opml"
)

func (v *View) restoreLayout(data []byte, noAccount bool) error {
	// Older accounts can supply a text size. Excerpt count zero is a valid
	// choice, so apply the default before decoding missing layout settings.
	layout := sharedLayout{Appearance: v.Appearance, Timeline: Timeline{Excerpts: 2}}
	if err := json.Unmarshal(data, &layout); err != nil {
		return err
	}
	v.Appearance, v.Timeline, v.Workspace = layout.Appearance, layout.Timeline, layout.Workspace
	if layout.History.valid() {
		v.History = layout.History
	}
	if noAccount {
		v.Geometry, v.Splitter = layout.Geometry, layout.Splitter
	}
	return nil
}

func (s *DB) Restore(ctx context.Context) (Library, error) {
	var id int64
	var layout []byte
	if err := s.db.QueryRowContext(ctx, "SELECT coalesce(active,0),layout FROM settings").Scan(&id, &layout); err != nil {
		return Library{}, err
	}
	if id == 0 {
		var lib Library
		err := lib.View.restoreLayout(layout, true)
		return lib, err
	}
	return s.openAccount(ctx, id)
}

// Import refreshes the subscription list and first page for one account.
// Missing articles may still be on a later page, so retain them.
func (s *DB) Import(ctx context.Context, endpoint, user string, subs []freshrss.Subscription, articles []Article) (lib Library, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Library{}, err
	}
	defer rollback(tx, &err)
	var id int64
	if err = tx.QueryRowContext(ctx, `INSERT INTO accounts(endpoint,username) VALUES(?,?)
		ON CONFLICT(endpoint,username) DO UPDATE SET username=excluded.username RETURNING id`, endpoint, user).Scan(&id); err != nil {
		return Library{}, err
	}
	if err = updateLibrary(ctx, tx, id, subs, articles); err != nil {
		return Library{}, err
	}
	if err = tx.Commit(); err != nil {
		return Library{}, err
	}
	return s.openAccount(ctx, id)
}

// Refresh commits subscriptions, new items and verified changes to older
// items together. Keep the current local value of flags edited during the
// pull, even if an undo or acknowledgement already removed the queue entry.
func (s *DB) Refresh(ctx context.Context, id int64, subs []freshrss.Subscription, articles []Article, protected ...Edit) (lib Library, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Library{}, err
	}
	defer rollback(tx, &err)
	if err = updateLibrary(ctx, tx, id, subs, articles, protected...); err != nil {
		return Library{}, err
	}
	if err = tx.Commit(); err != nil {
		return Library{}, err
	}
	return s.openAccount(ctx, id)
}

func updateLibrary(ctx context.Context, tx *sql.Tx, id int64, subs []freshrss.Subscription, articles []Article, protected ...Edit) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM feeds WHERE account=?", id); err != nil {
		return err
	}
	for _, sub := range subs {
		feedURL := sub.FeedURL
		if opml.URLKey(feedURL) == "" {
			feedURL = ""
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO feeds(account,id,title,folder,icon_url,website_url,feed_url) VALUES(?,?,?,?,?,?,?)",
			id, sub.ID, sub.Title, sub.Folder, sub.IconURL, sub.WebsiteURL, feedURL); err != nil {
			return err
		}
	}
	return insertArticles(ctx, tx, id, articles, true, protected...)
}

func (s *DB) Append(ctx context.Context, id int64, items []Article) (err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollback(tx, &err)
	if err = insertArticles(ctx, tx, id, items, false); err != nil {
		return err
	}
	return tx.Commit()
}

func insertArticles(ctx context.Context, tx *sql.Tx, id int64, items []Article, refresh bool, protected ...Edit) error {
	type key struct{ id, flag string }
	keep := make(map[key]bool, len(protected))
	for _, e := range protected {
		keep[key{e.ID, e.Flag}] = true
	}
	query := `INSERT INTO articles(account,id,feed_id,feed,title,author,html,body,url,published,is_read,starred,enclosures)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(account,id) DO `
	if refresh {
		query += `UPDATE SET feed_id=excluded.feed_id,feed=excluded.feed,title=excluded.title,author=excluded.author,
			html=excluded.html,body=excluded.body,url=excluded.url,published=excluded.published,enclosures=excluded.enclosures,
			reader_html=CASE WHEN articles.url=excluded.url THEN reader_html ELSE '' END,
			reader_text=CASE WHEN articles.url=excluded.url THEN reader_text ELSE '' END,
			reader_scroll=CASE WHEN articles.url=excluded.url THEN reader_scroll ELSE 0 END,
			reader_max=CASE WHEN articles.url=excluded.url THEN reader_max ELSE 0 END,
			is_read=CASE WHEN ? OR EXISTS(SELECT 1 FROM edits WHERE account=excluded.account AND article=excluded.id AND flag=?)
				THEN articles.is_read ELSE excluded.is_read END,
			starred=CASE WHEN ? OR EXISTS(SELECT 1 FROM edits WHERE account=excluded.account AND article=excluded.id AND flag=?)
				THEN articles.starred ELSE excluded.starred END`
	} else {
		query += "NOTHING"
	}
	stmt, err := tx.PrepareContext(ctx, query)
	if err != nil {
		return err
	}
	for _, a := range items {
		args := []any{id, a.ID, a.FeedID, a.Feed, a.Title, a.Author, a.HTML, a.Text, a.URL, a.Published, a.Read, a.Starred, a.Enclosures}
		if refresh {
			args = append(args, a.MissingFlags || keep[key{a.ID, freshrss.Read}], freshrss.Read,
				a.MissingFlags || keep[key{a.ID, freshrss.Starred}], freshrss.Starred)
		}
		if _, err := stmt.ExecContext(ctx, args...); err != nil {
			return errors.Join(err, stmt.Close())
		}
	}
	return stmt.Close()
}

func (s *DB) openAccount(ctx context.Context, id int64) (Library, error) {
	if err := s.Trim(ctx, id); err != nil {
		return Library{}, err
	}
	return s.load(ctx, id)
}

func (s *DB) load(ctx context.Context, id int64) (lib Library, err error) {
	lib.ID = id
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return lib, err
	}
	defer rollback(tx, &err)
	var view, layout, labels []byte
	if err = tx.QueryRowContext(ctx, "SELECT endpoint,username,view,(SELECT layout FROM settings),article_labels FROM accounts WHERE id=?", id).Scan(&lib.Endpoint, &lib.User, &view, &layout, &labels); err != nil {
		return lib, err
	}
	if err = json.Unmarshal(view, &lib.View); err != nil {
		return lib, err
	}
	if err = json.Unmarshal(labels, &lib.Labels); err != nil {
		return lib, err
	}
	if err = lib.View.restoreLayout(layout, false); err != nil {
		return lib, err
	}
	rows, err := tx.QueryContext(ctx, "SELECT id,title,folder,icon_url,website_url,feed_url FROM feeds WHERE account=? ORDER BY rowid", id)
	if err != nil {
		return lib, err
	}
	for rows.Next() {
		var sub freshrss.Subscription
		if err = rows.Scan(&sub.ID, &sub.Title, &sub.Folder, &sub.IconURL, &sub.WebsiteURL, &sub.FeedURL); err != nil {
			return lib, err
		}
		lib.Subscriptions = append(lib.Subscriptions, sub)
	}
	if err = rows.Err(); err != nil {
		return lib, err
	}
	rows, err = tx.QueryContext(ctx, `SELECT id,feed_id,feed,title,author,html,body,url,published,is_read,starred,reader_html,reader_text,enclosures,
		feed_scroll,feed_max,reader_scroll,reader_max,read_later
		FROM articles WHERE account=? ORDER BY published DESC,id DESC`, id)
	if err != nil {
		return lib, err
	}
	for rows.Next() {
		var a Article
		if err = rows.Scan(&a.ID, &a.FeedID, &a.Feed, &a.Title, &a.Author, &a.HTML, &a.Text, &a.URL,
			&a.Published, &a.Read, &a.Starred, &a.ReaderHTML, &a.ReaderText, &a.Enclosures,
			&a.Positions.Feed.Scroll, &a.Positions.Feed.Max, &a.Positions.Reader.Scroll, &a.Positions.Reader.Max, &a.Later); err != nil {
			return lib, err
		}
		lib.Articles = append(lib.Articles, a)
	}
	if err = rows.Err(); err != nil {
		return lib, err
	}
	rows, err = tx.QueryContext(ctx, "SELECT revision,article,flag,value,upload_at,original IS NOT NULL FROM edits WHERE account=? ORDER BY revision", id)
	if err != nil {
		return lib, err
	}
	for rows.Next() {
		var e Edit
		if err = rows.Scan(&e.Revision, &e.ID, &e.Flag, &e.Value, &e.UploadAt, &e.Cancelable); err != nil {
			return lib, err
		}
		lib.Pending = append(lib.Pending, e)
	}
	if err = rows.Err(); err != nil {
		return lib, err
	}
	lib.ImageFeeds, err = loadFeedGrants(ctx, tx, "SELECT feed FROM image_feeds WHERE account=?", id)
	if err != nil {
		return lib, err
	}
	lib.ReaderFeeds, err = loadFeedGrants(ctx, tx, "SELECT feed FROM reader_feeds WHERE account=?", id)
	if err != nil {
		return lib, err
	}
	return lib, tx.Commit()
}

func loadFeedGrants(ctx context.Context, tx *sql.Tx, query string, account int64) (map[string]bool, error) {
	rows, err := tx.QueryContext(ctx, query, account)
	if err != nil {
		return nil, err
	}
	var grants map[string]bool
	for rows.Next() {
		var feed string
		if err := rows.Scan(&feed); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		if grants == nil {
			grants = make(map[string]bool)
		}
		grants[feed] = true
	}
	return grants, rows.Err()
}
