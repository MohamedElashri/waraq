package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestArticleEnclosuresMigration(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "library.db")
	old, err := sql.Open("sqlite3", path)
	check(t, err)
	_, err = old.Exec(schemaV1 + schemaV2 + schemaV3 + schemaV4 + schemaV5 + schemaV6 +
		schemaV7 + schemaV8 + schemaV9 + schemaV10 + schemaV11 + `
		INSERT INTO accounts(id,endpoint,username,view) VALUES(1,'https://reader.example','alice','{}');
		UPDATE settings SET active=1;
		INSERT INTO articles(account,id,feed_id,feed,title,html,body,url,published,is_read,starred)
			VALUES(1,'one','feed','Journal','Headline','<p>Text</p>','Text','https://example.org/article',3,0,1);`)
	check(t, err)
	check(t, old.Close())

	db := openTestDB(t, path)
	original, err := db.Restore(ctx)
	check(t, err)
	if len(original.Articles) != 1 || original.Articles[0].Enclosures != "" || !original.Articles[0].Starred {
		t.Fatalf("migration changed existing article data: %+v", original.Articles)
	}
	item := original.Articles[0]
	item.Enclosures = `[{"URL":"https://example.org/podcast","Kind":"audio"}]`
	_, err = db.Refresh(ctx, original.ID, nil, []Article{item})
	check(t, err)
	extra := Article{ID: "older", FeedID: "feed", Enclosures: `[{"URL":"https://example.org/clip","Kind":"video"}]`}
	check(t, db.Append(ctx, original.ID, []Article{extra}))
	check(t, db.Close())

	db = openTestDB(t, path)
	got, err := db.Restore(ctx)
	check(t, err)
	if len(got.Articles) != 2 || got.Articles[0].Enclosures != item.Enclosures || got.Articles[1].Enclosures != extra.Enclosures {
		t.Fatalf("offline restore lost enclosures: %+v", got.Articles)
	}
	item.Enclosures = ""
	got, err = db.Refresh(ctx, original.ID, nil, []Article{item})
	check(t, err)
	if got.Articles[0].Enclosures != "" || got.Articles[1].Enclosures != extra.Enclosures {
		t.Fatalf("refresh retained stale media or removed another article's media: %+v", got.Articles)
	}
}
