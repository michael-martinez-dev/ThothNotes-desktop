package backend

import (
	"database/sql"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"ThothNotes/backend/knowledge"
)

func testDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := openDatabase(path)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	return pool
}

func execSQL(t *testing.T, db *sql.DB, query string) {
	t.Helper()
	if _, err := db.Exec(query); err != nil {
		t.Fatal(err)
	}
}

func number(t *testing.T, db *sql.DB, query string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func await(t *testing.T, db *sql.DB, query string, want int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		got := number(t, db, query)
		if got == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s: got %d, want %d", query, got, want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestIndexLifecycle(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "notes.db"))
	defer store.Close()
	saved, err := store.Create(Note{Title: "Test", Content: "# TCP\nOne\n\nTwo", Tags: []Tag{{Name: "net"}}})
	if err != nil {
		t.Fatal(err)
	}
	db := store.index.db
	await(t, db, "SELECT count(*) FROM note_chunks WHERE heading='TCP'", 2)
	version := number(t, db, "SELECT id FROM indexing_jobs")
	saved.Important = true
	saved, err = store.Update(saved)
	if err != nil {
		t.Fatal(err)
	}
	if number(t, db, "SELECT id FROM indexing_jobs") != version {
		t.Fatal("star requeued the note")
	}
	saved.Content = "## UDP\nThree"
	saved, err = store.Update(saved)
	if err != nil {
		t.Fatal(err)
	}
	await(t, db, "SELECT count(*) FROM note_chunks WHERE heading='UDP' AND body='Three' AND ordinal=0", 1)
	if number(t, db, "SELECT count(*) FROM note_chunks") != 1 {
		t.Fatal("stale passages")
	}
	got, err := store.Get(saved.ID)
	if err != nil || !reflect.DeepEqual(saved, got) {
		t.Fatalf("source changed: %+v %v", got, err)
	}
	if err := store.Delete(saved.ID); err != nil {
		t.Fatal(err)
	}
	if number(t, db, "SELECT (SELECT count(*) FROM note_chunks)+(SELECT count(*) FROM indexing_jobs)") != 0 {
		t.Fatal("orphan index data")
	}
}

func TestIndexRejectsObsoleteJob(t *testing.T) {
	// No running worker. Interleave a stale publish with real SQLite writes.
	db := testDB(t, filepath.Join(t.TempDir(), "notes.db"))
	execSQL(t, db, "INSERT INTO notes(id,title,content,created_date) VALUES(1,'before','old',CURRENT_TIMESTAMP)")
	ctx := t.Context()
	for _, write := range []string{"UPDATE notes SET content='edited'", "DELETE FROM notes"} {
		job, err := nextJob(ctx, db)
		if err != nil {
			t.Fatal(err)
		}
		execSQL(t, db, write)
		if err := job.publish(ctx, db, knowledge.Split(job.title, job.summary, job.content)); err != nil {
			t.Fatal(err)
		}
		if number(t, db, "SELECT count(*) FROM note_chunks") != 0 {
			t.Fatal("published stale work")
		}
	}
}

func TestIndexRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.db")
	db := testDB(t, path)
	// Simulate the database before this upgrade, including nullable fields.
	execSQL(t, db, `DROP TRIGGER thoth_index_create; DROP TRIGGER thoth_index_edit;
        DROP TRIGGER thoth_index_delete; DROP TABLE indexing_jobs; DROP TABLE note_chunks;
        INSERT INTO notes(id,title,content,created_date) VALUES (1,'existing','first',CURRENT_TIMESTAMP);`)
	db.Close()
	db = testDB(t, path)
	if number(t, db, "SELECT count(*) FROM indexing_jobs WHERE indexed_version=0") != 1 {
		t.Fatal("missing backfill")
	}
	execSQL(t, db, `INSERT INTO notes(title,content,created_date) VALUES('interrupted','second',CURRENT_TIMESTAMP);`)
	db.Close()
	s := NewStore(path)
	defer s.Close()
	if _, err := s.GetAll(); err != nil {
		t.Fatal(err)
	}
	await(t, s.index.db, "SELECT count(*) FROM note_chunks WHERE body IN ('first','second')", 2)
	if number(t, s.index.db, "SELECT count(*) FROM indexing_jobs WHERE indexed_version=0") != 0 {
		t.Fatal("unfinished work")
	}
}

func TestFailedIndexRetriesWithoutBlockingOtherNotes(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "notes.db"))
	defer s.Close()
	if err := s.open(); err != nil {
		t.Fatal(err)
	}
	db := s.index.db
	execSQL(t, db, `CREATE TRIGGER fail_chunk BEFORE INSERT ON note_chunks WHEN NEW.ordinal=1
        BEGIN SELECT RAISE(ABORT,'injected failure'); END`)
	if _, err := s.Create(Note{Title: "bad", Content: "one\n\ntwo"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(Note{Title: "good", Content: "three"}); err != nil {
		t.Fatal(err)
	}
	await(t, db, "SELECT count(*) FROM indexing_jobs WHERE attempts>0", 1)
	await(t, db, "SELECT count(*) FROM note_chunks WHERE body='three'", 1)
	if number(t, db, "SELECT count(*) FROM note_chunks") != 1 {
		t.Fatal("partially published failed note")
	}
	execSQL(t, db, "DROP TRIGGER fail_chunk")
	await(t, db, "SELECT count(*) FROM note_chunks", 3)
}
