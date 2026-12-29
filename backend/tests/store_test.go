package backend_tests

import (
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"ThothNotes/backend"
	"gorm.io/gorm"
)

func openNotes(t *testing.T) (*backend.NotesHandler, *sql.DB) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "notes.db")
	store := backend.NewStore(path)
	t.Cleanup(func() { store.Close() })
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return backend.NewNotesHandlers(store), db
}

func TestNoteLifecycle(t *testing.T) {
	h, db := openNotes(t)
	first, err := h.CreateNoteWithTags("New Note", "summary", "text", true,
		[]backend.Tag{{Name: " go "}, {Name: ""}, {Name: "go"}, {Name: "old"}})
	if err != nil || first.ID == 0 || first.CreatedDate.IsZero() || len(first.Tags) != 2 {
		t.Fatalf("create: %+v, %v", first, err)
	}
	second, err := h.CreateNoteWithTags("other", "", "", false, []backend.Tag{{Name: "go"}})
	if err != nil || len(second.Tags) != 1 || second.Tags[0].ID != first.Tags[0].ID {
		t.Fatalf("shared tag: %+v, %v", second, err)
	}
	updated, err := h.UpdateNoteByID(first.ID, "edited", "", "", false, []backend.Tag{{Name: "go"}})
	if err != nil || updated.ID != first.ID || !updated.CreatedDate.Equal(first.CreatedDate) ||
		!updated.UpdatedDate.After(first.UpdatedDate) || updated.Title != "edited" || updated.Summary != "" ||
		updated.Content != "" || updated.Important || !reflect.DeepEqual(updated.Tags, second.Tags) {
		t.Fatalf("update: %+v, %v", updated, err)
	}
	notes, err := h.GetNotes()
	if err != nil || len(notes) != 2 || notes[0].ID != second.ID || !reflect.DeepEqual(notes[1], updated) {
		t.Fatalf("list: %+v, %v", notes, err)
	}
	cleared, err := h.UpdateNoteByID(first.ID, "edited", "", "", false, nil)
	if err != nil || len(cleared.Tags) != 0 {
		t.Fatalf("clear tags: %+v, %v", cleared, err)
	}
	if err := h.DeleteNoteByID(second.ID); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM note_tags").Scan(&count); err != nil || count != 0 {
		t.Fatalf("leftover links: %d, %v", count, err)
	}
	if _, err := h.GetNoteByID(first.ID); err != nil {
		t.Fatal(err)
	}
	if missing, err := h.GetNoteByID(second.ID); !errors.Is(err, gorm.ErrRecordNotFound) || missing.ID != 0 {
		t.Fatalf("stale read: %+v, %v", missing, err)
	}
	if _, err := h.UpdateNoteByID(second.ID, "resurrected", "", "", false, nil); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("edited a deleted note: %v", err)
	}
	if err := h.DeleteNoteByID(second.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("second delete: %v", err)
	}
}

func TestTagFailureRollsBackEdit(t *testing.T) {
	h, db := openNotes(t)
	original, err := h.CreateNoteWithTags("original", "summary", "text", true, []backend.Tag{{Name: "keep"}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TRIGGER fail_link BEFORE INSERT ON note_tags
        BEGIN SELECT RAISE(ABORT, 'forced link failure'); END`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = h.UpdateNoteByID(original.ID, "changed", "", "", false, []backend.Tag{{Name: "reject"}}); err == nil {
		t.Fatal("expected an error saving the new tag")
	}
	got, err := h.GetNoteByID(original.ID)
	if err != nil || !reflect.DeepEqual(got, original) {
		t.Fatalf("original changed after failed edit: %+v, %v", got, err)
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM tags").Scan(&count); err != nil || count != 1 {
		t.Fatalf("tag leaked after rollback: %d, %v", count, err)
	}
}

func TestOpenFailureReachesCaller(t *testing.T) {
	store := backend.NewStore(t.TempDir()) // A directory cannot be opened as a SQLite file.
	defer store.Close()
	h := backend.NewNotesHandlers(store)
	if _, err := h.GetNotes(); err == nil {
		t.Fatal("expected a database error when loading")
	}
	if _, err := h.CreateNote("title", "", "", false); err == nil {
		t.Fatal("expected a database error when writing")
	}
}

// Create the tables from the v2 release directly, before the new driver opens them.
func TestExistingNotebook(t *testing.T) {
	h, db := openNotes(t)
	_, err := db.Exec(`
		CREATE TABLE notes (id integer, title varchar(100) NOT NULL, summary varchar(500),
			content text, created_date datetime NOT NULL, updated_date datetime, important numeric, PRIMARY KEY (id));
		CREATE TABLE tags (id integer, name varchar(100) NOT NULL, PRIMARY KEY (id));
		CREATE TABLE note_tags (note_id integer, tag_id integer, PRIMARY KEY (note_id,tag_id),
			CONSTRAINT fk_note_tags_note FOREIGN KEY (note_id) REFERENCES notes(id),
			CONSTRAINT fk_note_tags_tag FOREIGN KEY (tag_id) REFERENCES tags(id));
		INSERT INTO notes VALUES (12, 'Downlink', 'Telemetry', '## Fragments',
			'2026-12-24 09:30:00+00:00', '2026-12-25 08:30:00+00:00', 1);
		INSERT INTO tags VALUES (9, 'space');
		INSERT INTO note_tags VALUES (12, 9);`)
	if err != nil {
		t.Fatal(err)
	}
	n, err := h.GetNoteByID(12)
	if err != nil || n.Title != "Downlink" || n.Content != "## Fragments" || !n.Important ||
		n.CreatedDate.IsZero() || len(n.Tags) != 1 || n.Tags[0].Name != "space" {
		t.Fatalf("read legacy note: %+v, %v", n, err)
	}
	saved, err := h.UpdateNoteByID(n.ID, "Updated", n.Summary, n.Content, n.Important, n.Tags)
	if err != nil || saved.ID != n.ID || !saved.CreatedDate.Equal(n.CreatedDate) ||
		saved.Title != "Updated" || !reflect.DeepEqual(saved.Tags, n.Tags) {
		t.Fatalf("edit legacy note: %+v, %v", saved, err)
	}
}

func TestIncompatibleNotebookIsNotChanged(t *testing.T) {
	h, db := openNotes(t)
	if _, err := db.Exec("CREATE TABLE notes (body text); INSERT INTO notes VALUES ('keep me')"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.GetNotes(); err == nil {
		t.Fatal("expected a schema error")
	}
	var body string
	if err := db.QueryRow("SELECT * FROM notes").Scan(&body); err != nil || body != "keep me" {
		t.Fatalf("existing note changed: %q, %v", body, err)
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type = 'table'").Scan(&count); err != nil || count != 1 {
		t.Fatalf("schema changed: %d, %v", count, err)
	}
}
