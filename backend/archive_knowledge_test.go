package backend

import (
	"archive/zip"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func analyzedNotebook(t *testing.T) *Store {
	t.Helper()
	s := testNotebook(t)
	h := NewNotesHandlers(s)
	for _, n := range []Note{
		{Title: "Telemetry", Content: "# Counters\nSequence numbers identify missing frames."},
		{Title: "IPv4", Content: "# Reassembly\nThe bitmap shows missing byte ranges."},
		{Title: "Short", Content: "Hello"},
	} {
		if _, err := s.Create(n); err != nil {
			t.Fatal(err)
		}
	}
	await(t, s.index.db, "SELECT count(*) FROM note_chunks", 3)
	f := &testExtractor{revision: "evidence-v1/test:1/digest"}
	for i := 0; i < 3; i++ {
		p, err := s.index.analyze(t.Context(), f, "test:1", 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, input := range p.Inputs {
			if err := h.SaveEmbeddings([]Embedding{{input.Hash, testVector(1, 0)}}); err != nil {
				t.Fatal(err)
			}
		}
	}
	batch, err := h.PendingEmbeddings()
	if err != nil || len(batch.Inputs) != 3 {
		t.Fatal(err, batch)
	}
	for _, item := range batch.Inputs {
		if err := h.SaveEmbeddings([]Embedding{{item.Hash, testVector(0, 1)}}); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func TestPortableKnowledgeOffline(t *testing.T) {
	src, dst := analyzedNotebook(t), testNotebook(t)
	if _, err := dst.Create(Note{Title: "Local only", Content: "Preserve me."}); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "portable.thoth")
	out, err := transferAt(src, file).Export()
	if err != nil || out.Runs != 3 || out.Concepts != 2 || out.Vectors != 5 {
		t.Fatal(out, err)
	}
	to := transferAt(dst, file)
	preview, err := to.Preview()
	if err != nil || !reflect.DeepEqual(preview, out) || number(t, dst.index.db, "SELECT count(*) FROM concept_runs") != 0 {
		t.Fatal(preview, err)
	}
	report, err := to.ImportCopy()
	if err != nil || !reflect.DeepEqual(report, preview) {
		t.Fatal(report, err)
	}
	h := NewNotesHandlers(dst)
	db := dst.index.db
	id := number(t, db, "SELECT id FROM notes WHERE title='Telemetry'")
	target := number(t, db, "SELECT id FROM notes WHERE title='IPv4'")
	if id == 1 {
		t.Fatal("test requires new IDs")
	}
	// No worker, Ollama request or encoder call is needed to restore results.
	got, err := h.NoteConcepts(id)
	if err != nil || len(got) != 1 || !got[0].Embedded || got[0].Heading != "Counters" || got[0].Model != "test:1" {
		t.Fatal(got, err)
	}
	r, err := h.Discover(t.Context(), id)
	if err != nil || len(r.Matches) != 1 || r.Matches[0].NoteID != target {
		t.Fatal(r, err)
	}
	matches, err := h.SemanticSearch(testVector(0, 1), false)
	if err != nil || len(matches) != 3 {
		t.Fatal(matches, err)
	}
	f := &testExtractor{revision: "evidence-v1/test:1/digest"}
	p, err := dst.index.analyze(t.Context(), f, "test:1", id)
	if err != nil || p.Completed != 1 || f.calls != 0 || len(p.Inputs) != 0 {
		t.Fatal(p, err)
	}
	again, err := to.Preview()
	if err != nil || again.Duplicates != 3 || again.Runs+again.Notes+again.Vectors != 0 {
		t.Fatal(again, err)
	}
	to.Cancel()
	n, err := dst.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	n.Content = "Replaced the text."
	if _, err := dst.Update(n); err != nil {
		t.Fatal(err)
	}
	if d, err := h.Discover(t.Context(), id); err != nil || d.Ready {
		t.Fatal("stale concepts", d, err)
	}
}

func TestImportMissingKnowledgeAndProtectLocalWork(t *testing.T) {
	src, dst := analyzedNotebook(t), testNotebook(t)
	path := filepath.Join(t.TempDir(), "old.thoth")
	out, err := transferAt(src, path).ExportNotesOnly()
	if err != nil || out.Vectors+out.Runs != 0 {
		t.Fatal(err, out)
	}
	a, err := openArchive(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if a.Version != 1 || len(a.File) != 1 {
		t.Fatal("expected legacy format")
	}
	if _, err := dst.importArchive(a); err != nil {
		t.Fatal(err)
	}
	await(t, dst.index.db, "SELECT count(*) FROM note_chunks", 3)
	path = filepath.Join(t.TempDir(), "new.thoth")
	if _, err := transferAt(src, path).Export(); err != nil {
		t.Fatal(err)
	}
	to := transferAt(dst, path)
	preview, err := to.Preview()
	if err != nil || preview.Notes != 0 || preview.Concepts != 2 || preview.Vectors != 5 {
		t.Fatal(err, preview)
	}
	// A mobile edit after preview wins over the old copy.
	id := number(t, dst.index.db, "SELECT id FROM notes WHERE title='IPv4'")
	n, err := dst.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	n.Content = "An edit on the phone."
	if _, err := dst.Update(n); err != nil {
		t.Fatal(err)
	}
	report, err := to.ImportCopy()
	if err != nil || report.Notes != 0 || report.Concepts != 1 || report.Vectors != 3 || len(report.Conflicts) != 1 {
		t.Fatal(report, err)
	}
	if got, err := dst.Get(id); err != nil || got.Content != n.Content {
		t.Fatal(got, err)
	}
	execSQL(t, dst.index.db, "UPDATE concepts SET vector=NULL")
	preview, err = to.Preview()
	if err != nil || preview.Concepts != 0 || preview.Vectors != 1 {
		t.Fatal(preview, err)
	}
	if _, err := to.ImportCopy(); err != nil {
		t.Fatal(err)
	}
	if number(t, dst.index.db, "SELECT count(vector) FROM concepts") != 1 {
		t.Fatal("missing vector not repaired")
	}
	execSQL(t, dst.index.db, "UPDATE concepts SET abstraction='My local analysis',vector=NULL")
	preview, err = to.Preview()
	if err != nil || preview.Vectors+preview.Runs != 0 {
		t.Fatal(preview, err)
	}
	if _, err := to.ImportCopy(); err != nil {
		t.Fatal(err)
	}
	if number(t, dst.index.db, "SELECT count(*) FROM concepts WHERE abstraction='My local analysis' AND vector IS NULL") != 1 {
		t.Fatal("replaced local work")
	}
}

func TestKnowledgeArchiveValidation(t *testing.T) {
	src := analyzedNotebook(t)
	path := filepath.Join(t.TempDir(), "source.thoth")
	if _, err := transferAt(src, path).Export(); err != nil {
		t.Fatal(err)
	}
	a, err := openArchive(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	data, _ := json.Marshal(a.notebookFile)
	saved, _ := json.Marshal(portableKnowledge{indexVersion, semanticModel, a.analysis})
	for _, test := range []string{"unknown ID", "stale hash", "invented quote", "short vector", "NaN", "not normalized", "incompatible"} {
		t.Run(test, func(t *testing.T) {
			var k portableKnowledge
			if err := json.Unmarshal(saved, &k); err != nil {
				t.Fatal(err)
			}
			n := k.Notes[a.Notes[0].UUID]
			for _, run := range n.Runs {
				switch test {
				case "unknown ID":
					k.Notes["unknown"] = n
				case "stale hash":
					n.Runs["invalid"] = run
				case "invented quote":
					run.Concepts[0].Evidence = "This does not exist."
				case "short vector":
					run.Concepts[0].Vector = []byte{0}
				case "NaN":
					binary.LittleEndian.PutUint32(run.Concepts[0].Vector, math.Float32bits(float32(math.NaN())))
				case "not normalized":
					for _, v := range n.Passages {
						clear(v)
					}
				case "incompatible":
					k.Encoder = "another-model"
				}
				break
			}
			file := filepath.Join(t.TempDir(), "modified.thoth")
			f, err := os.Create(file)
			if err != nil {
				t.Fatal(err)
			}
			z := zip.NewWriter(f)
			w, _ := z.Create(manifestPath)
			w.Write(data)
			w, _ = z.Create(knowledgePath)
			json.NewEncoder(w).Encode(k)
			if err := z.Close(); err != nil {
				t.Fatal(err)
			}
			f.Close()
			dst := testNotebook(t)
			to := transferAt(dst, file)
			defer to.Cancel()
			r, err := to.Preview()
			if test == "incompatible" {
				if err != nil || !r.Incompatible || r.Notes != 3 || r.Vectors+r.Concepts != 0 {
					t.Fatal(r, err)
				}
				if _, err := to.ImportCopy(); err != nil {
					t.Fatal(err)
				}
				if number(t, dst.index.db, "SELECT count(*) FROM concepts") != 0 {
					t.Fatal("incompatible analysis imported")
				}
			} else if err == nil {
				t.Fatal("accepted invalid analysis")
			}
		})
	}
}

func TestKnowledgeImportRollback(t *testing.T) {
	src, dst := analyzedNotebook(t), testNotebook(t)
	path := filepath.Join(t.TempDir(), "test.thoth")
	if _, err := transferAt(src, path).Export(); err != nil {
		t.Fatal(err)
	}
	to := transferAt(dst, path)
	if _, err := to.Preview(); err != nil {
		t.Fatal(err)
	}
	execSQL(t, dst.index.db, `CREATE TRIGGER fail BEFORE INSERT ON concepts WHEN NEW.evidence LIKE '%bitmap%' BEGIN SELECT RAISE(ABORT,'full'); END;`)
	if _, err := to.ImportCopy(); err == nil {
		t.Fatal("expected rollback")
	}
	for _, table := range []string{"notes", "note_identity", "indexing_jobs", "note_chunks", "concepts", "concept_runs", "semantic_passages"} {
		if number(t, dst.index.db, "SELECT count(*) FROM "+table) != 0 {
			t.Fatal("partial import", table)
		}
	}
}

func TestIdenticalContentSeparateIdentities(t *testing.T) {
	src, dst := analyzedNotebook(t), testNotebook(t)
	n, err := dst.Create(Note{Title: "Telemetry", Content: "# Counters\nSequence numbers identify missing frames."})
	if err != nil {
		t.Fatal(err)
	}
	await(t, dst.index.db, "SELECT count(*) FROM note_chunks", 1)
	path := filepath.Join(t.TempDir(), "test.thoth")
	if _, err := transferAt(src, path).Export(); err != nil {
		t.Fatal(err)
	}
	to := transferAt(dst, path)
	if _, err := to.Preview(); err != nil {
		t.Fatal(err)
	}
	r, err := to.ImportCopy()
	if err != nil || r.Duplicates != 1 || r.Notes != 2 || r.Concepts != 2 {
		t.Fatal(r, err)
	}
	got, err := dst.Get(n.ID)
	if err != nil || !got.UpdatedDate.Equal(n.UpdatedDate) {
		t.Fatal(got, err)
	}
	if v, err := NewNotesHandlers(dst).NoteConcepts(n.ID); err != nil || len(v) != 1 || !v[0].Embedded {
		t.Fatal(v, err)
	}
}
