package backend

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"ThothNotes/backend/knowledge"
)

type testExtractor struct {
	revision string
	calls    int
	extract  func(context.Context, knowledge.Passage) ([]knowledge.Concept, error)
}

func (f *testExtractor) Revision(context.Context) (string, error) { return f.revision, nil }
func (f *testExtractor) ExtractConcepts(ctx context.Context, p knowledge.Passage) ([]knowledge.Concept, error) {
	f.calls++
	if f.extract != nil {
		return f.extract(ctx, p)
	}
	return []knowledge.Concept{
		{Name: "Gap detection", Evidence: p.Body, Abstraction: "Compare expected and received identifiers."},
		{Name: "Invented", Evidence: "Lost data is recovered automatically.", Abstraction: "Unsupported recovery."},
	}, nil
}

func TestConceptLifecycle(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "notes.db")
	s := NewStore(path)
	defer s.Close()
	n, err := s.Create(Note{Title: "Network", Content: "# Frames\nSequence numbers identify gaps."})
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.Create(Note{Title: "Other", Content: "Short"})
	if err != nil {
		t.Fatal(err)
	}
	await(t, s.index.db, "SELECT count(*) FROM note_chunks", 2)
	provider := &testExtractor{revision: "v1"}
	h := NewNotesHandlers(s)
	step := func(w *indexWorker, id int) ConceptProgress {
		t.Helper()
		progress, err := w.analyze(ctx, provider, "local", id)
		if err != nil {
			t.Fatal(err)
		}
		return progress
	}
	r := step(s.index, n.ID)
	if r.Completed != 1 || r.Total != 1 || len(r.Inputs) != 1 || r.Waiting || provider.calls != 1 {
		t.Fatalf("%+v", r)
	}
	key := r.Inputs[0].Hash
	if err := h.SaveEmbeddings([]Embedding{{key, testVector(1, 0)}}); err != nil {
		t.Fatal(err)
	}
	if number(t, s.index.db, "SELECT count(vector) FROM semantic_passages") != 0 {
		t.Fatal("wrote concept into passage vectors")
	}
	items, err := h.NoteConcepts(n.ID)
	if err != nil || len(items) != 1 || !items[0].Embedded || items[0].Heading != "Frames" || items[0].Name != "Gap detection" {
		t.Fatal(items, err)
	}
	if x := step(s.index, 0); x.Completed != 2 || x.Total != 2 || len(x.Inputs) != 0 || provider.calls != 1 {
		t.Fatal(x)
	}
	if x := step(s.index, other.ID); x.Completed != 1 || provider.calls != 1 {
		t.Fatal(x)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := NewStore(path)
	defer reopened.Close()
	if err := reopened.open(); err != nil {
		t.Fatal(err)
	}
	if x := step(reopened.index, n.ID); provider.calls != 1 || len(x.Inputs) != 0 {
		t.Fatal("missed persisted cache", x)
	}
	provider.revision = "v2"
	if x := step(reopened.index, n.ID); provider.calls != 2 || len(x.Inputs) != 1 {
		t.Fatal("missed provider change", x)
	}
	n.Content += "\n\nOne new paragraph here."
	if _, err := reopened.Update(n); err != nil {
		t.Fatal(err)
	}
	await(t, reopened.index.db, "SELECT count(*) FROM note_chunks", 3)
	if x := step(reopened.index, n.ID); provider.calls != 3 || x.Completed != 2 {
		t.Fatal("did not reuse unchanged text", x)
	}
	if err := reopened.Delete(n.ID); err != nil {
		t.Fatal(err)
	}
	if number(t, reopened.index.db, "SELECT count(*) FROM concepts") != 0 {
		t.Fatal("orphan concepts")
	}
}

func TestLateOrCancelledAnalysis(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "notes.db"))
	defer s.Close()
	n, err := s.Create(Note{Title: "Old", Content: "Some old passage here."})
	if err != nil {
		t.Fatal(err)
	}
	await(t, s.index.db, "SELECT count(*) FROM note_chunks", 1)
	started, finish := make(chan struct{}), make(chan struct{})
	provider := &testExtractor{revision: "demo", extract: func(ctx context.Context, p knowledge.Passage) ([]knowledge.Concept, error) {
		close(started)
		select {
		case <-finish:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		return []knowledge.Concept{{Name: "Old", Evidence: p.Body, Abstraction: "An old example."}}, nil
	}}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := s.index.analyze(ctx, provider, "local", n.ID); done <- err }()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	n.Content = "Now a different idea."
	if _, err := s.Update(n); err != nil {
		t.Fatal(err)
	}
	close(finish)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	await(t, s.index.db, "SELECT count(*) FROM note_chunks WHERE body='Now a different idea.'", 1)
	provider.extract = func(context.Context, knowledge.Passage) ([]knowledge.Concept, error) {
		cancel()
		return nil, context.Canceled
	}
	if _, err := s.index.analyze(ctx, provider, "local", n.ID); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if number(t, s.index.db, "SELECT count(*) FROM concept_runs") != 0 {
		t.Fatal("stale run")
	}
}
