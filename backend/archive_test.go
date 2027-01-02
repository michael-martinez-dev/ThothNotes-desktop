package backend

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testNotebook(t *testing.T) *Store {
	t.Helper()
	s := NewStore(filepath.Join(t.TempDir(), "notes.db"))
	t.Cleanup(func() { s.Close() })
	if err := s.open(); err != nil {
		t.Fatal(err)
	}
	return s
}

func transferAt(s *Store, path string) *NotebookTransfer {
	return NewNotebookTransfer(s, func() (string, error) { return path, nil }, func(string) (string, error) { return path, nil })
}

func attachment(t *testing.T, s *Store) string {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	h, err := NewNotesHandlers(s).stageBytes("test.png", b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestArchiveRoundTrip(t *testing.T) {
	src, dst := testNotebook(t), testNotebook(t)
	hash := attachment(t, src)
	content := "![diagram](thoth-asset://" + hash + ")"
	first, err := src.Create(Note{Title: "Telemetry", Summary: "A summary", Important: true, Content: content, Tags: []Tag{{Name: "space"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.Create(Note{Title: "Other", Content: content}); err != nil {
		t.Fatal(err)
	}
	if _, err := dst.Create(Note{Title: "Phone note", Content: "Local only"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "test.thoth")
	from := transferAt(src, path)
	report, err := from.Export()
	if err != nil || report.Notes != 2 || report.Images != 1 {
		t.Fatal(report, err)
	}
	if _, err = from.Export(); err == nil {
		t.Fatal("overwrote backup")
	}
	to := transferAt(dst, path)
	report, err = to.Preview()
	if err != nil || report.Notes != 2 || number(t, dst.index.db, "SELECT count(*) FROM notes") != 1 {
		t.Fatal(report, err)
	}
	to.Cancel()
	if _, err := to.ImportCopy(); err == nil {
		t.Fatal("imported after cancel")
	}
	if _, err := to.Preview(); err != nil {
		t.Fatal(err)
	}
	report, err = to.ImportCopy()
	if err != nil || report.Notes != 2 {
		t.Fatal(report, err)
	}
	db := dst.index.db
	await(t, db, "SELECT count(*) FROM notes", 3)
	await(t, db, "SELECT count(*) FROM note_assets", 2)
	await(t, db, "SELECT count(*) FROM semantic_passages", 4)
	id := number(t, db, "SELECT id FROM notes WHERE title='Telemetry'")
	got, err := dst.Get(id)
	if err != nil || got.ID == first.ID || !got.CreatedDate.Equal(first.CreatedDate) || !got.UpdatedDate.Equal(first.UpdatedDate) || got.Content != content || !got.Important || got.Summary != first.Summary || len(got.Tags) != 1 || got.Tags[0].Name != "space" {
		t.Fatal(first, got, err)
	}
	if _, err := dst.savedImage(hash); err != nil {
		t.Fatal(err)
	}
	report, err = to.Preview()
	if err != nil || report.Duplicates != 2 || report.Notes != 0 {
		t.Fatal(report, err)
	}
	got.Title = "Edited on phone"
	if _, err = dst.Update(got); err != nil {
		t.Fatal(err)
	}
	report, err = to.ImportCopy()
	if err != nil || report.Notes != 0 || report.Duplicates != 1 || len(report.Conflicts) != 1 {
		t.Fatal(report, err)
	}
}

func TestArchiveRollback(t *testing.T) {
	src, dst := testNotebook(t), testNotebook(t)
	h := attachment(t, src)
	for _, name := range []string{"first", "second"} {
		if _, err := src.Create(Note{Title: name, Content: "thoth-asset://" + h}); err != nil {
			t.Fatal(err)
		}
	}
	p := filepath.Join(t.TempDir(), "copy.thoth")
	if _, err := transferAt(src, p).Export(); err != nil {
		t.Fatal(err)
	}
	to := transferAt(dst, p)
	if _, err := to.Preview(); err != nil {
		t.Fatal(err)
	}
	execSQL(t, dst.index.db, `CREATE TRIGGER fail BEFORE INSERT ON notes WHEN NEW.title='second' BEGIN SELECT RAISE(ABORT,'test'); END;`)
	if _, err := to.ImportCopy(); err == nil {
		t.Fatal("expected error")
	}
	for _, table := range []string{"notes", "assets", "note_assets", "note_identity", "indexing_jobs"} {
		if number(t, dst.index.db, "SELECT count(*) FROM "+table) != 0 {
			t.Fatal(table)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dst.path), imagePath(h, "png"))); !os.IsNotExist(err) {
		t.Fatal("orphan file", err)
	}
}

func TestArchiveRejectsInvalidEntries(t *testing.T) {
	n := portableNote{UUID: "01234567-0123-4123-8123-0123456789ab", Content: "thoth-asset://" + strings.Repeat("a", 64)}
	m, _ := json.Marshal(notebookFile{Version: 1, Notes: []portableNote{n}})
	for _, extra := range []string{"", "../unsafe", "images/" + strings.Repeat("a", 64), manifestPath} {
		p := filepath.Join(t.TempDir(), "corrupt.thoth")
		f, _ := os.Create(p)
		z := zip.NewWriter(f)
		w, _ := z.Create(manifestPath)
		w.Write(m)
		if extra != "" {
			w, _ = z.Create(extra)
			w.Write([]byte("corrupt"))
		}
		z.Close()
		f.Close()
		if _, err := openArchive(p); err == nil {
			t.Fatal("accepted bad archive", extra)
		}
	}
}

func TestIdentityUpgrade(t *testing.T) {
	s := testNotebook(t)
	execSQL(t, s.index.db, `DROP TRIGGER thoth_uuid_delete; DROP TRIGGER thoth_uuid_insert; DROP TABLE note_identity;
 INSERT INTO notes(title,created_date) VALUES ('existing',CURRENT_TIMESTAMP);`)
	var id string
	for i := 0; i < 2; i++ {
		if err := s.db.Transaction(initializeIdentities); err != nil {
			t.Fatal(err)
		}
		var actual string
		if err := s.index.db.QueryRow("SELECT uuid FROM note_identity").Scan(&actual); err != nil || !uuidPattern.MatchString(actual) || (i > 0 && id != actual) {
			t.Fatal(actual, err)
		}
		id = actual
	}
	execSQL(t, s.index.db, "DELETE FROM notes")
	if number(t, s.index.db, "SELECT count(*) FROM note_identity") != 0 {
		t.Fatal("stale identity")
	}
}
