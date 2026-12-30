package backend_tests

import (
	"bytes"
	"database/sql"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ThothNotes/backend"
)

func openAt(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func sqlCount(t *testing.T, db *sql.DB, table string, want int) {
	t.Helper()
	var count int
	if err := db.QueryRow("SELECT count(*) FROM " + table).Scan(&count); err != nil || count != want {
		t.Fatalf("%s count = %d, want %d: %v", table, count, want, err)
	}
}

func TestLegacyNotebookImportsWALOnce(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "notes.db")
	old := backend.NewStore(path)
	n, err := old.Create(backend.Note{Title: "original", Tags: []backend.Tag{{Name: "IP"}}})
	if err != nil {
		t.Fatal(err)
	}
	old.Close()
	db := openAt(t, path)
	if _, err = db.Exec("PRAGMA journal_mode=WAL; UPDATE notes SET content='committed in WAL'"); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	store := backend.NewNotebook(home, "")
	got, err := store.Get(n.ID)
	if err != nil || got.Content != "committed in WAL" || len(got.Tags) != 1 || !got.CreatedDate.Equal(n.CreatedDate) {
		t.Fatalf("import: %+v %v", got, err)
	}
	got.Title = "new location"
	if _, err = store.Update(got); err != nil {
		t.Fatal(err)
	}
	store.Close()
	reopened := backend.NewNotebook(home, "")
	defer reopened.Close()
	if got, err = reopened.Get(n.ID); err != nil || got.Title != "new location" {
		t.Fatalf("reimported: %+v %v", got, err)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("legacy file changed")
	}
	var title string
	if err = db.QueryRow("SELECT title FROM notes").Scan(&title); err != nil || title != "original" {
		t.Fatal("legacy row changed")
	}
}

func TestBadLegacyDatabaseDoesNotPublishOrBlockCustomNotebook(t *testing.T) {
	home := t.TempDir()
	db := openAt(t, filepath.Join(home, "notes.db"))
	if _, err := db.Exec("CREATE TABLE unrelated(body text)"); err != nil {
		t.Fatal(err)
	}
	store := backend.NewNotebook(home, "")
	defer store.Close()
	if _, err := store.GetAll(); err == nil {
		t.Fatal("accepted unrelated notebook")
	}
	files, err := os.ReadDir(filepath.Join(home, ".thoth"))
	if err != nil || len(files) != 0 {
		t.Fatalf("left partial import: %v %v", files, err)
	}
	custom := backend.NewNotebook(home, filepath.Join(home, "custom notebook"))
	defer custom.Close()
	if rows, err := custom.GetAll(); err != nil || len(rows) != 0 {
		t.Fatalf("custom notebook: %v %v", rows, err)
	}
}

func pngData(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 4, 3))
	img.Set(2, 2, color.RGBA{R: 200, A: 255})
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func requestImage(store *backend.Store, hash string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	store.ImageMiddleware(http.NotFoundHandler()).ServeHTTP(w, httptest.NewRequest("GET", "/thoth-images/"+hash, nil))
	return w
}

func TestImagesPreviewCancelDeduplicationAndSharedLinks(t *testing.T) {
	root := t.TempDir()
	store := backend.NewNotebook("", root)
	h := backend.NewNotesHandlers(store)
	if _, err := h.GetNotes(); err != nil {
		t.Fatal(err)
	}
	db := openAt(t, filepath.Join(root, "notes.db"))
	data := pngData(t)
	stage := func(name string) string {
		id, err := h.StageImage(name, base64.StdEncoding.EncodeToString(data))
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	id := stage("map.png")
	if r := requestImage(store, id); r.Code != 200 || !bytes.Equal(r.Body.Bytes(), data) {
		t.Fatal("missing preview")
	}
	h.DiscardImages()
	if r := requestImage(store, id); r.Code != 404 {
		t.Fatal("preview survived discard")
	}
	sqlCount(t, db, "assets", 0)
	if _, err := os.Stat(filepath.Join(root, "assets")); !os.IsNotExist(err) {
		t.Fatal("cancel left files")
	}

	if stage("../../map.png") != id {
		t.Fatal("ID depends on filename")
	}
	md := "![Map](thoth-asset://" + id + " \"width=240\")"
	first, err := h.CreateNote("First", "", md+"\n"+md, false)
	if err != nil {
		t.Fatal(err)
	}
	if stage("renamed.png") != id {
		t.Fatal("duplicate ID")
	}
	second, err := h.CreateNote("Second", "", md, false)
	if err != nil {
		t.Fatal(err)
	}
	sqlCount(t, db, "assets", 1)
	sqlCount(t, db, "note_assets", 2)
	files, err := os.ReadDir(filepath.Join(root, "assets", "images"))
	if err != nil || len(files) != 1 || files[0].Name() != id+".png" {
		t.Fatalf("unexpected images: %v %v", files, err)
	}
	if err = h.DeleteNoteByID(first.ID); err != nil {
		t.Fatal(err)
	}
	store.Close()
	store = backend.NewNotebook("", root)
	defer store.Close()
	sqlCount(t, db, "note_assets", 1)
	if r := requestImage(store, id); r.Code != 200 || r.Header().Get("Content-Type") != "image/png" || !bytes.Equal(r.Body.Bytes(), data) {
		t.Fatal("lost shared image after reopen")
	}
	second.Content = "removed"
	if _, err := store.Update(second); err != nil {
		t.Fatal(err)
	}
	sqlCount(t, db, "note_assets", 0)
	sqlCount(t, db, "assets", 1)
}

func TestImageFailureRollsBackSaveAndAllowsRetry(t *testing.T) {
	root := t.TempDir()
	store := backend.NewNotebook("", root)
	defer store.Close()
	h := backend.NewNotesHandlers(store)
	note, err := h.CreateNote("Before", "", "text", false)
	if err != nil {
		t.Fatal(err)
	}
	db := openAt(t, filepath.Join(root, "notes.db"))
	if _, err = db.Exec("CREATE TRIGGER reject BEFORE INSERT ON note_assets BEGIN SELECT RAISE(ABORT,'failed link'); END"); err != nil {
		t.Fatal(err)
	}
	id, err := h.StageImage("test.png", base64.StdEncoding.EncodeToString(pngData(t)))
	if err != nil {
		t.Fatal(err)
	}
	note.Content = "![Test](thoth-asset://" + id + ")"
	if _, err = store.Update(note); err == nil {
		t.Fatal("save succeeded despite trigger")
	}
	sqlCount(t, db, "assets", 0)
	if files, err := os.ReadDir(filepath.Join(root, "assets", "images")); err != nil || len(files) != 0 {
		t.Fatalf("orphaned file: %v %v", files, err)
	}
	if n, err := store.Get(note.ID); err != nil || n.Content != "text" {
		t.Fatal("failed save changed note")
	}
	if _, err = db.Exec("DROP TRIGGER reject"); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Update(note); err != nil {
		t.Fatal(err)
	}
	sqlCount(t, db, "note_assets", 1)
	if err = os.Remove(filepath.Join(root, "assets", "images", id+".png")); err != nil {
		t.Fatal(err)
	}
	if r := requestImage(store, id); r.Code != 404 {
		t.Fatal("served missing file")
	}
}

func TestRejectInvalidImagesAndPaths(t *testing.T) {
	store := backend.NewNotebook("", t.TempDir())
	defer store.Close()
	h := backend.NewNotesHandlers(store)
	for _, data := range []string{"bad", base64.StdEncoding.EncodeToString([]byte("<svg/>")), base64.StdEncoding.EncodeToString(pngData(t)[:32]), strings.Repeat("A", 16<<20+1)} {
		if _, err := h.StageImage("looks-like.png", data); err == nil {
			t.Fatal("accepted invalid image")
		}
	}
	for _, name := range []string{"../notes.db", "%2e%2e/notes.db", strings.Repeat("a", 64) + ".png"} {
		if r := requestImage(store, name); r.Code != 404 {
			t.Fatalf("accepted path: %s", name)
		}
	}
}

func TestNativeDropOnlyConsumesLatestTokenOnce(t *testing.T) {
	store := backend.NewNotebook("", t.TempDir())
	defer store.Close()
	h := backend.NewNotesHandlers(store)
	dir := t.TempDir()
	path := filepath.Join(dir, "Lunar map.png")
	data := pngData(t)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	invalid := filepath.Join(dir, "invalid.png")
	if err := os.WriteFile(invalid, []byte("plain text"), 0600); err != nil {
		t.Fatal(err)
	}
	stale := backend.QueueImageDrop(h, []string{path})
	token := backend.QueueImageDrop(h, []string{path, invalid, dir, "relative.png"})
	for _, bad := range []string{"", path, stale} {
		if _, err := h.StageDroppedImages(bad); err == nil {
			t.Fatal("accepted invalid token")
		}
	}
	results, err := h.StageDroppedImages(token)
	if err != nil || len(results) != 4 {
		t.Fatalf("drop: %v %v", results, err)
	}
	if _, err := h.StageDroppedImages(token); err == nil {
		t.Fatal("reused a drop")
	}
	first := results[0]
	if first.Name != "Lunar map.png" || first.Error != "" || first.ID == "" {
		t.Fatalf("first result: %+v", first)
	}
	if got := requestImage(store, first.ID); got.Code != 200 || !bytes.Equal(got.Body.Bytes(), data) {
		t.Fatal("preview differed from dropped file")
	}
	for _, other := range results[1:] {
		if other.Error == "" || other.ID != "" {
			t.Fatalf("invalid file accepted: %+v", other)
		}
	}
	h.DiscardImages()
	if requestImage(store, first.ID).Code != 404 {
		t.Fatal("drop survived cancel")
	}
}
