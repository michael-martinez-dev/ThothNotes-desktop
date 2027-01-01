package backend

import (
	"math"
	"path/filepath"
	"strings"
	"testing"

	"ThothNotes/backend/knowledge"
)

func testVector(x, y float32) []float32 {
	v := make([]float32, dimensions)
	v[0], v[1] = x, y
	return v
}

func TestSemanticPassages(t *testing.T) {
	block := knowledge.Chunk{Heading: "Network", Body: "Send to host 10.0.0.1. Every frame carries a counter.\nShort."}
	ps := semanticPassages([]knowledge.Chunk{block, block, {Body: "Pasted image"}, {Body: "Image"}})
	if len(ps) != 3 || ps[0].Body != block.Body || ps[1].Body != "Send to host 10.0.0.1." || ps[2].Body != "Every frame carries a counter." {
		t.Fatalf("unexpected passages: %+v", ps)
	}
	block.Heading = "Other"
	if semanticPassages([]knowledge.Chunk{block})[0].Hash == ps[0].Hash {
		t.Fatal("heading not included in cache key")
	}
}

func TestSemanticSearch(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "notes.db"))
	defer s.Close()
	h := NewNotesHandlers(s)
	for _, n := range []Note{
		{Title: "Frames", Content: "# Telemetry\nFrames can arrive late. Detect gaps using counters."},
		{Title: "Packets", Content: "Reassembly", Important: true},
		{Title: "Music", Content: "Guitar", Important: true},
	} {
		if _, err := s.Create(n); err != nil {
			t.Fatal(err)
		}
	}
	await(t, s.index.db, "SELECT count(*) FROM semantic_passages", 5)
	pending, err := h.PendingEmbeddings()
	if err != nil || pending.Indexing || len(pending.Inputs) != 5 {
		t.Fatalf("pending %+v %v", pending, err)
	}
	var batch []Embedding
	for _, p := range pending.Inputs {
		v := testVector(1, 1)
		switch p.Text {
		case "Telemetry — Detect gaps using counters.":
			v = testVector(5, 0)
		case "Reassembly":
			v = testVector(3, 4)
		case "Guitar":
			v = testVector(1, 4)
		}
		batch = append(batch, Embedding{p.Hash, v})
	}
	if err := h.SaveEmbeddings(batch); err != nil {
		t.Fatal(err)
	}
	results, err := h.SemanticSearch(testVector(2, 0), false)
	if err != nil || len(results) != 2 || results[0].Snippet != "Detect gaps using counters." || results[0].Heading != "Telemetry" ||
		results[1].Snippet != "Reassembly" || math.Abs(results[1].Score-0.6) > 1e-6 {
		t.Fatalf("results %+v %v", results, err)
	}
	pinned, err := h.SemanticSearch(testVector(2, 0), true)
	if err != nil || len(pinned) != 1 || pinned[0] != results[1] {
		t.Fatalf("pinned %+v %v", pinned, err)
	}
}

func TestSemanticCacheLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.db")
	s := NewStore(path)
	t.Cleanup(func() { s.Close() })
	n, err := s.Create(Note{Title: "Test", Content: "Keep me\n\nReplace me"})
	if err != nil {
		t.Fatal(err)
	}
	await(t, s.index.db, "SELECT count(*) FROM semantic_passages", 2)
	h := NewNotesHandlers(s)
	pending, err := h.PendingEmbeddings()
	if err != nil || len(pending.Inputs) != 2 {
		t.Fatalf("pending %+v %v", pending, err)
	}
	var old []Embedding
	for _, p := range pending.Inputs {
		old = append(old, Embedding{p.Hash, testVector(1, 0)})
	}
	for _, invalid := range [][]float32{{1}, testVector(0, 0), testVector(float32(math.NaN()), 1), testVector(1, float32(math.Inf(1)))} {
		if h.SaveEmbeddings([]Embedding{old[0], {old[1].Hash, invalid}}) == nil ||
			number(t, s.index.db, "SELECT count(vector) FROM semantic_passages") != 0 {
			t.Fatal("invalid batch was not rolled back")
		}
		if _, err := h.SemanticSearch(invalid, false); err == nil {
			t.Fatal("accepted invalid query")
		}
	}
	if err := h.SaveEmbeddings(old); err != nil {
		t.Fatal(err)
	}
	n.Content = strings.Replace(n.Content, "Replace me", "New text", 1)
	if _, err := s.Update(n); err != nil {
		t.Fatal(err)
	}
	if hits, err := h.SemanticSearch(testVector(1, 0), false); err != nil || len(hits) > 1 || (len(hits) == 1 && hits[0].Snippet != "Keep me") {
		t.Fatalf("stale match %+v %v", hits, err)
	}
	await(t, s.index.db, "SELECT count(*) FROM semantic_passages WHERE body='New text'", 1)
	s.Close()
	reopened := NewStore(path)
	defer reopened.Close()
	h = NewNotesHandlers(reopened)
	for i := range old {
		old[i].Values = testVector(0, 1)
	}
	if err := h.SaveEmbeddings(old); err != nil {
		t.Fatal(err)
	}
	pending, err = h.PendingEmbeddings()
	if err != nil || len(pending.Inputs) != 1 || pending.Inputs[0].Text != "New text" {
		t.Fatalf("cache %+v %v", pending, err)
	}
	if hits, err := h.SemanticSearch(testVector(1, 0), false); err != nil || len(hits) != 1 || hits[0].Snippet != "Keep me" {
		t.Fatalf("cache %+v %v", hits, err)
	}
	if err := reopened.Delete(n.ID); err != nil {
		t.Fatal(err)
	}
	if err := h.SaveEmbeddings(old); err != nil || number(t, reopened.index.db, "SELECT count(*) FROM semantic_passages") != 0 {
		t.Fatal("deleted passages recreated", err)
	}
}

func TestSemanticUpgradeAndLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.db")
	db := testDB(t, path)
	execSQL(t, db, `DROP TRIGGER thoth_semantic_delete;
        DROP TABLE semantic_passages;
        WITH RECURSIVE ids(n) AS (VALUES(1) UNION ALL SELECT n+1 FROM ids WHERE n < 12)
        INSERT INTO notes(id,title,content,created_date,important)
        SELECT n,'Example','Shared passage',CURRENT_TIMESTAMP,n=12 FROM ids;
        UPDATE indexing_jobs SET indexed_version=1;`)
	db.Close()
	s := NewStore(path)
	defer s.Close()
	h := NewNotesHandlers(s)
	if _, err := h.GetNotes(); err != nil {
		t.Fatal(err)
	}
	await(t, s.index.db, "SELECT count(*) FROM semantic_passages", 12)
	b, err := h.PendingEmbeddings()
	if err != nil || len(b.Inputs) != 1 {
		t.Fatalf("duplicate inputs %+v %v", b, err)
	}
	q := testVector(1, 0)
	if err := h.SaveEmbeddings([]Embedding{{b.Inputs[0].Hash, q}}); err != nil {
		t.Fatal(err)
	}
	hits, err := h.SemanticSearch(q, false)
	if err != nil || len(hits) != maxMatches || hits[0].NoteID != 1 || hits[len(hits)-1].NoteID != maxMatches {
		t.Fatalf("rank limit %+v %v", hits, err)
	}
	hits, err = h.SemanticSearch(q, true)
	if err != nil || len(hits) != 1 || hits[0].NoteID != 12 {
		t.Fatalf("filter before limit %+v %v", hits, err)
	}
}
