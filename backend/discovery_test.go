package backend

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"ThothNotes/backend/knowledge"
)

func TestDiscoveryNeedsEvidenceBeyondLabels(t *testing.T) {
	makeConcept := func(name, abstract string, x float32) indexedConcept {
		v := ConceptView{Name: name, Abstraction: abstract, Evidence: name + " is in the note"}
		c := indexedConcept{view: v, terms: explanationTerms(v)}
		c.vector[0] = x
		return c
	}
	source := makeConcept("Sequence numbers", "Using sequence numbers to detect missing or out-of-order data packets.", 1)
	for _, test := range []struct {
		candidate indexedConcept
		want      bool
	}{
		{makeConcept("Byte stream", "An ordered sequence of bytes without message boundaries.", .572), false},
		{makeConcept("Bitmap tracking", "Check missing ranges of received fragments.", .538), true},
		{makeConcept("File check", "Look for missing files.", .32), false},
		{makeConcept("Completeness", "Find absent entries.", .73), true},
		{source, false},
	} {
		if got := connectionScore(&source, &test.candidate) > 0; got != test.want {
			t.Errorf("%s: got %v", test.candidate.view.Name, got)
		}
	}
}

func TestDiscoveryStoredPairs(t *testing.T) {
	ctx := t.Context()
	s := NewStore(filepath.Join(t.TempDir(), "notes.db"))
	defer s.Close()
	h := NewNotesHandlers(s)
	discover := func(id int) DiscoveryResult {
		t.Helper()
		r, err := h.Discover(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := discover(1); r.Ready || r.Others || len(r.Matches) != 0 {
		t.Fatal(r)
	}
	provider := &testExtractor{revision: "test", extract: func(_ context.Context, p knowledge.Passage) ([]knowledge.Concept, error) {
		return []knowledge.Concept{{Name: p.Heading, Abstraction: "Detect missing information.", Evidence: p.Body}}, nil
	}}
	add := func(title string, content string) Note {
		t.Helper()
		n, err := s.Create(Note{Title: title, Content: content})
		if err != nil {
			t.Fatal(err)
		}
		await(t, s.index.db, fmt.Sprintf("SELECT count(*) FROM indexing_jobs WHERE note_id=%d AND indexed_version=%d", n.ID, indexVersion), 1)
		return n
	}
	embed := func(n Note, x, y float32) {
		t.Helper()
		r, err := s.index.analyze(ctx, provider, "test", n.ID)
		if err != nil || len(r.Inputs) != 1 {
			t.Fatal(err, r)
		}
		if err = h.SaveEmbeddings([]Embedding{{r.Inputs[0].Hash, testVector(x, y)}}); err != nil {
			t.Fatal(err)
		}
	}
	a := add("Telemetry", "# Numbers\nCounters reveal missing frames.")
	embed(a, 1, 0)
	if r := discover(a.ID); !r.Ready || r.Others || len(r.Matches) != 0 {
		t.Fatal(r)
	}
	b := add("Fragments", "# Map\nMark received ranges.\n\n# Gaps\nHoles indicate absent bytes.")
	embed(b, 3, 2)
	embed(b, 1, 0)
	r := discover(a.ID)
	if !r.Others || len(r.Matches) != 1 || r.Matches[0].NoteID != b.ID || r.Matches[0].Here.Evidence != "Counters reveal missing frames." || r.Matches[0].There.Heading != "Gaps" || r.Matches[0].There.Evidence != "Holes indicate absent bytes." {
		t.Fatalf("%+v", r)
	}
	if rev := discover(b.ID); len(rev.Matches) != 1 || rev.Matches[0].There.Name != "Numbers" {
		t.Fatal(rev)
	}
	// No stale matches after edits, including before the new index is ready.
	b.Content = "# New\nThis is different material."
	if _, err := s.Update(b); err != nil {
		t.Fatal(err)
	}
	if len(discover(a.ID).Matches) != 0 {
		t.Fatal("stale pair")
	}
	await(t, s.index.db, "SELECT count(*) FROM note_chunks", 2)
	embed(b, 0, 1)
	if r := discover(a.ID); !r.Others || len(r.Matches) != 0 {
		t.Fatal(r)
	}
	var ids []int
	for i := 0; i < 5; i++ {
		n := add("example", fmt.Sprintf("# Item %d\nAnother observation number %d.", i, i))
		embed(n, 4, 1)
		ids = append(ids, n.ID)
	}
	r = discover(a.ID)
	if len(r.Matches) != 3 {
		t.Fatal(r)
	}
	for i, m := range r.Matches {
		if m.NoteID != ids[i] {
			t.Fatal("unstable order", r)
		}
	}
	if err := s.Delete(ids[0]); err != nil {
		t.Fatal(err)
	}
	if discover(a.ID).Matches[0].NoteID != ids[1] {
		t.Fatal("deleted target")
	}
	if _, err := s.index.db.Exec("UPDATE concept_runs SET revision='old' WHERE note_id=?", a.ID); err != nil {
		t.Fatal(err)
	}
	if discover(a.ID).Ready {
		t.Fatal("used incompatible vectors")
	}
}
