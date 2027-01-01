// Package store owns Waraq's local library. A login password or session token
// is never required to read it.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	_ "github.com/mattn/go-sqlite3"

	"waraq/internal/freshrss"
)

type DB struct{ db *sql.DB }

// Max records the scroll range so a position can survive a layout change.
type Position struct{ Scroll, Max int }

type Positions struct{ Feed, Reader Position }

type Article struct {
	ID, FeedID, Feed, Title, Author string
	HTML, Text, URL                 string
	ReaderHTML, ReaderText          string
	Enclosures                      string // Validated audio and video links encoded as JSON.
	Positions                       Positions
	Published                       int64
	Read, Starred, Later            bool
	MissingFlags                    bool // Incoming item omitted categories. Preserve existing flags.
}

type Edit struct {
	Revision   int64
	ID, Flag   string
	Value      bool
	Cancelable bool
	UploadAt   int64 // Unix milliseconds. Zero for changes queued before schema v7.
}

// Appearance is embedded so existing layout JSON keeps its FontSize key.
type Appearance struct {
	FontFamily, Theme                            string
	ArabicFontFamily                             string `json:",omitempty"`
	FontSize                                     int
	LineSpacing, ParagraphSpacing, ColumnWidth   string
	InterfaceFont, AccentColor                   string `json:",omitempty"`
	InterfaceSize                                int    `json:",omitempty"`
	TextAlignment, DefaultReaderView, LinkAction string `json:",omitempty"`
	HideArticleDetails                           bool   `json:",omitempty"`
}

type Timeline struct {
	Density                string
	Excerpts               int
	OldestFirst, HideIcons bool
	HideThumbnails         bool `json:",omitempty"`
}

type Workspace struct {
	Layout                    string
	Splitters                 map[string][]byte
	ToolbarOrder, HiddenTools []string
	CompactToolbar            bool
	ToolbarWidthPercent       int `json:",omitempty"`
	HiddenToolbarControls     []string
	ToolbarMigrated           bool              `json:",omitempty"`
	HideReadFeeds             bool              `json:",omitempty"`
	SmartFeedOrder            []string          `json:",omitempty"`
	HiddenSmartFeeds          []string          `json:",omitempty"`
	Shortcuts                 map[string]string `json:",omitempty"`
}

type sharedLayout struct {
	Appearance
	History            HistoryLimit
	Timeline           Timeline
	Workspace          Workspace
	Geometry, Splitter []byte
}

type SearchFilter struct {
	ReadOnly, Starred bool
	Days              int
}

type SavedSearch struct {
	Name, Query, Scope string
	UnreadOnly         bool
	Filter             SearchFilter
}

type View struct {
	Saved  []SavedSearch
	Filter SearchFilter
	Appearance
	History                      HistoryLimit `json:"-"`
	Timeline                     Timeline     `json:"-"`
	Workspace                    Workspace    `json:"-"`
	Scope, Search, Article       string
	UnreadOnly                   bool
	Collapsed                    []string
	FullHistoryHead              string          `json:",omitempty"`
	LastSync                     int64           `json:",omitempty"`
	AutoReaderFeeds              map[string]bool `json:",omitempty"`
	MutedFeeds                   map[string]bool `json:",omitempty"`
	Scroll, ListScroll           int
	ReaderView                   bool
	AutoConnect                  bool
	ManualRead, Notify           bool
	SyncMinutes, NotificationMin int `json:",omitempty"`
	Geometry, Splitter           []byte
	Changes                      map[string]Positions `json:"-"`
}

type Library struct {
	ID             int64
	Endpoint, User string
	Subscriptions  []freshrss.Subscription
	ImageFeeds     map[string]bool
	ReaderFeeds    map[string]bool
	Labels         freshrss.ArticleLabels
	Articles       []Article
	Pending        []Edit
	View           View
}

func Path() (string, error) {
	root := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(root) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		root = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(root, "waraq", "library.db"), nil
}

func Open(path string) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = f.Close(); err != nil {
		return nil, err
	}
	u := url.URL{Scheme: "file", Path: path, RawQuery: "_foreign_keys=on&_busy_timeout=250&_journal_mode=WAL&_synchronous=FULL"}
	db, err := sql.Open("sqlite3", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &DB{db}
	if err := s.migrate(); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return s, nil
}

func (s *DB) Close() error { return s.db.Close() }

// Commit and context cancellation can both finish the transaction before
// the deferred rollback runs. Preserve any other error alongside the cause.
func rollback(tx *sql.Tx, cause *error) {
	if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		*cause = errors.Join(*cause, err)
	}
}

const schemaV1 = `
CREATE TABLE accounts (
	id INTEGER PRIMARY KEY, endpoint TEXT NOT NULL, username TEXT NOT NULL,
	view TEXT NOT NULL DEFAULT '{}', UNIQUE(endpoint, username)
);
CREATE TABLE settings (
	id INTEGER PRIMARY KEY CHECK(id=1), active INTEGER REFERENCES accounts,
	layout TEXT NOT NULL DEFAULT '{}'
);
INSERT INTO settings(id) VALUES(1);
CREATE TABLE feeds (
	account INTEGER NOT NULL REFERENCES accounts, id TEXT NOT NULL,
	title TEXT NOT NULL, folder TEXT NOT NULL, PRIMARY KEY(account,id)
);
CREATE TABLE articles (
	account INTEGER NOT NULL REFERENCES accounts, id TEXT NOT NULL, feed_id TEXT NOT NULL,
	feed TEXT NOT NULL, title TEXT NOT NULL, html TEXT NOT NULL, body TEXT NOT NULL,
	url TEXT NOT NULL, published INTEGER NOT NULL, is_read INTEGER NOT NULL,
	starred INTEGER NOT NULL, PRIMARY KEY(account,id)
);
CREATE INDEX recent ON articles(account,published DESC,id DESC);
CREATE TABLE edits (
	revision INTEGER PRIMARY KEY AUTOINCREMENT, account INTEGER NOT NULL,
	article TEXT NOT NULL, flag TEXT NOT NULL, value INTEGER NOT NULL,
	FOREIGN KEY(account,article) REFERENCES articles(account,id),
	UNIQUE(account,article,flag)
);
PRAGMA user_version=1;`

const schemaV2 = `
ALTER TABLE articles ADD COLUMN author TEXT NOT NULL DEFAULT '';
PRAGMA user_version=2;`

const schemaV3 = `
CREATE TABLE images (
	seq INTEGER PRIMARY KEY, account INTEGER NOT NULL REFERENCES accounts,
	url_hash BLOB NOT NULL, data BLOB NOT NULL, UNIQUE(account,url_hash)
);
CREATE TABLE image_feeds (
	account INTEGER NOT NULL REFERENCES accounts,
	feed TEXT NOT NULL, PRIMARY KEY(account,feed)
);
PRAGMA user_version=3;`

const schemaV4 = `
ALTER TABLE articles ADD COLUMN reader_html TEXT NOT NULL DEFAULT '';
ALTER TABLE articles ADD COLUMN reader_text TEXT NOT NULL DEFAULT '';
CREATE TABLE reader_feeds (
	account INTEGER NOT NULL REFERENCES accounts,
	feed TEXT NOT NULL, PRIMARY KEY(account,feed)
);
PRAGMA user_version=4;`

const schemaV5 = `
ALTER TABLE articles ADD COLUMN feed_scroll INTEGER NOT NULL DEFAULT 0;
ALTER TABLE articles ADD COLUMN feed_max INTEGER NOT NULL DEFAULT 0;
ALTER TABLE articles ADD COLUMN reader_scroll INTEGER NOT NULL DEFAULT 0;
ALTER TABLE articles ADD COLUMN reader_max INTEGER NOT NULL DEFAULT 0;
PRAGMA user_version=5;`

const schemaV6 = `
ALTER TABLE feeds ADD COLUMN icon_url TEXT NOT NULL DEFAULT '';
PRAGMA user_version=6;`

// NULL means an upload may already have reached FreshRSS. This includes
// pre-v7 edits, which did not distinguish waiting from attempted writes.
const schemaV7 = `
ALTER TABLE edits ADD COLUMN original INTEGER;
ALTER TABLE edits ADD COLUMN upload_at INTEGER NOT NULL DEFAULT 0;
PRAGMA user_version=7;`

const schemaV8 = `
ALTER TABLE articles ADD COLUMN read_later INTEGER NOT NULL DEFAULT 0;
PRAGMA user_version=8;`

const schemaV9 = `
ALTER TABLE feeds ADD COLUMN website_url TEXT NOT NULL DEFAULT '';
PRAGMA user_version=9;`

const schemaV10 = `
ALTER TABLE accounts ADD COLUMN article_labels TEXT NOT NULL DEFAULT 'null';
PRAGMA user_version=10;`

const schemaV11 = `
ALTER TABLE feeds ADD COLUMN feed_url TEXT NOT NULL DEFAULT '';
PRAGMA user_version=11;`

const schemaV12 = `
ALTER TABLE articles ADD COLUMN enclosures TEXT NOT NULL DEFAULT '';
PRAGMA user_version=12;`

func (s *DB) migrate() (err error) {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer rollback(tx, &err)
	var version int
	if err = tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	switch version {
	case 0:
		if _, err = tx.Exec(schemaV1); err != nil {
			return err
		}
		fallthrough
	case 1:
		if _, err = tx.Exec(schemaV2); err != nil {
			return err
		}
		fallthrough
	case 2:
		if _, err = tx.Exec(schemaV3); err != nil {
			return err
		}
		fallthrough
	case 3:
		if _, err = tx.Exec(schemaV4); err != nil {
			return err
		}
		fallthrough
	case 4:
		if _, err = tx.Exec(schemaV5); err != nil {
			return err
		}
		fallthrough
	case 5:
		if _, err = tx.Exec(schemaV6); err != nil {
			return err
		}
		fallthrough
	case 6:
		if _, err = tx.Exec(schemaV7); err != nil {
			return err
		}
		fallthrough
	case 7:
		if _, err = tx.Exec(schemaV8); err != nil {
			return err
		}
		fallthrough
	case 8:
		if _, err = tx.Exec(schemaV9); err != nil {
			return err
		}
		fallthrough
	case 9:
		if _, err = tx.Exec(schemaV10); err != nil {
			return err
		}
		fallthrough
	case 10:
		if _, err = tx.Exec(schemaV11); err != nil {
			return err
		}
		fallthrough
	case 11:
		if _, err = tx.Exec(schemaV12); err != nil {
			return err
		}
	case 12:
	default:
		return fmt.Errorf("unsupported library version %d", version)
	}
	return tx.Commit()
}

// Activate is separate from Import so cancelling a sign-in cannot switch
// the account restored on the next launch.
func (s *DB) Activate(id int64) error {
	_, err := s.db.Exec("UPDATE settings SET active=?", id)
	return err
}

func (s *DB) SaveView(account int64, view View, disconnect bool) (err error) {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer rollback(tx, &err)
	layout, err := json.Marshal(sharedLayout{
		Geometry: view.Geometry, Splitter: view.Splitter,
		Appearance: view.Appearance, History: view.History, Timeline: view.Timeline, Workspace: view.Workspace,
	})
	if err != nil {
		return err
	}
	if _, err = tx.Exec("UPDATE settings SET layout=?, active=CASE WHEN ? THEN NULL ELSE active END", layout, disconnect); err != nil {
		return err
	}
	if account != 0 {
		view.Appearance = Appearance{}
		if view.History != (HistoryLimit{}) {
			view.FullHistoryHead = ""
		}
		data, err := json.Marshal(view)
		if err != nil {
			return err
		}
		if _, err = tx.Exec("UPDATE accounts SET view=? WHERE id=?", data, account); err != nil {
			return err
		}
		if len(view.Changes) > 0 {
			if err = savePositions(tx, account, view.Changes); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// Update only existing articles. An intervening refresh may have discarded
// the extracted text because its original URL changed.
func savePositions(tx *sql.Tx, account int64, changes map[string]Positions) error {
	stmt, err := tx.Prepare(`UPDATE articles SET feed_scroll=?,feed_max=?,
		reader_scroll=CASE WHEN reader_html='' THEN 0 ELSE ? END,
		reader_max=CASE WHEN reader_html='' THEN 0 ELSE ? END
		WHERE account=? AND id=?`)
	if err != nil {
		return err
	}
	for id, p := range changes {
		if _, err := stmt.Exec(p.Feed.Scroll, p.Feed.Max, p.Reader.Scroll, p.Reader.Max, account, id); err != nil {
			return errors.Join(err, stmt.Close())
		}
	}
	return stmt.Close()
}

func (s *DB) Change(account int64, id, flag string, value bool) (Edit, error) {
	edits, err := s.ChangeMany(context.Background(), account, []string{id}, flag, value)
	if err != nil {
		return Edit{ID: id, Flag: flag, Value: value}, err
	}
	return edits[0], nil
}

// ChangeMany commits the visible flags and upload intents together for distinct
// article IDs. A zero revision means there is no longer anything to upload.
func (s *DB) ChangeMany(ctx context.Context, account int64, ids []string, flag string, value bool) (edits []Edit, err error) {
	column := "is_read"
	switch flag {
	case freshrss.Starred:
		column = "starred"
	case freshrss.Read:
	default:
		return nil, errors.New("unknown article flag")
	}
	if len(ids) == 0 {
		return nil, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer rollback(tx, &err)
	previous, err := tx.PrepareContext(ctx, `SELECT a.`+column+`,e.original,coalesce(e.revision,0),coalesce(e.upload_at,0)
		FROM articles a LEFT JOIN edits e ON e.account=a.account AND e.article=a.id AND e.flag=?
		WHERE a.account=? AND a.id=?`)
	if err != nil {
		return nil, err
	}
	update, err := tx.PrepareContext(ctx, "UPDATE articles SET "+column+"=? WHERE account=? AND id=?")
	if err != nil {
		return nil, err
	}
	queue, err := tx.PrepareContext(ctx, `INSERT OR REPLACE INTO edits(account,article,flag,value,original,upload_at)
		VALUES(?,?,?,?,?,?)`)
	if err != nil {
		return nil, err
	}
	cancel, err := tx.PrepareContext(ctx, "DELETE FROM edits WHERE account=? AND revision=?")
	if err != nil {
		return nil, err
	}
	uploadAt := time.Now().Add(time.Minute).UnixMilli()
	edits = make([]Edit, len(ids))
	for i, id := range ids {
		edit := Edit{ID: id, Flag: flag, Value: value}
		var current bool
		var original sql.NullBool
		if err := previous.QueryRowContext(ctx, flag, account, id).Scan(&current, &original, &edit.Revision, &edit.UploadAt); err != nil {
			return nil, err
		}
		edit.Cancelable = edit.Revision != 0 && original.Valid
		if current == value {
			edits[i] = edit // Repeating the same intent does not restart its timer.
			continue
		}
		if _, err := update.ExecContext(ctx, value, account, id); err != nil {
			return nil, err
		}
		if edit.Revision == 0 {
			original = sql.NullBool{Bool: current, Valid: true}
		} else if original.Valid && original.Bool == value {
			if _, err := cancel.ExecContext(ctx, account, edit.Revision); err != nil {
				return nil, err
			}
			edits[i] = Edit{ID: id, Flag: flag, Value: value}
			continue
		}
		result, err := queue.ExecContext(ctx, account, id, flag, value, original, uploadAt)
		if err != nil {
			return nil, err
		}
		revision, err := result.LastInsertId()
		if err != nil {
			return nil, err
		}
		edits[i] = Edit{Revision: revision, ID: id, Flag: flag, Value: value, UploadAt: uploadAt, Cancelable: original.Valid}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return edits, nil
}

// Claim records a possible upload before contacting FreshRSS. A stale
// callback must skip a revision that was cancelled or replaced while waiting.
func (s *DB) Claim(ctx context.Context, account, revision int64) (bool, error) {
	result, err := s.db.ExecContext(ctx, "UPDATE edits SET original=NULL WHERE account=? AND revision=?", account, revision)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}

func (s *DB) Acknowledge(ctx context.Context, account, revision int64) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM edits WHERE account=? AND revision=?", account, revision)
	return err
}

// CancelUnsent restores only the selected revisions that have never been
// claimed. A newer decision or a possible server write must survive.
func (s *DB) CancelUnsent(ctx context.Context, account int64, revisions []int64) (restored []Edit, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer rollback(tx, &err)
	for _, rev := range revisions {
		e := Edit{Revision: rev}
		err = tx.QueryRowContext(ctx, `DELETE FROM edits WHERE account=? AND revision=? AND original IS NOT NULL RETURNING article,flag,original`, account, rev).Scan(&e.ID, &e.Flag, &e.Value)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		column := "is_read"
		if e.Flag == freshrss.Starred {
			column = "starred"
		}
		if _, err = tx.ExecContext(ctx, "UPDATE articles SET "+column+"=? WHERE account=? AND id=?", e.Value, account, e.ID); err != nil {
			return nil, err
		}
		restored = append(restored, e)
	}
	return restored, tx.Commit()
}

func (s *DB) SetReadLater(account int64, id string, later bool) error {
	result, err := s.db.Exec("UPDATE articles SET read_later=? WHERE account=? AND id=?", later, account, id)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return sql.ErrNoRows
	}
	return err
}
