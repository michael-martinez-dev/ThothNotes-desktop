package backend

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"ThothNotes/backend/knowledge"
)

// A completed run may have zero suggestions. Keep that result too, so
// restarting the app does not repeatedly send the same text to Ollama.
const conceptSchema = `
 CREATE TABLE IF NOT EXISTS concept_runs (
    id INTEGER PRIMARY KEY AUTOINCREMENT, note_id INTEGER NOT NULL,
    source_hash TEXT NOT NULL, revision TEXT NOT NULL, model TEXT NOT NULL,
    UNIQUE(note_id,source_hash)
 );
 CREATE TABLE IF NOT EXISTS concepts (
    run_id INTEGER NOT NULL, name TEXT NOT NULL, evidence TEXT NOT NULL,
    abstraction TEXT NOT NULL, embedding_key TEXT NOT NULL, vector BLOB,
    PRIMARY KEY(run_id,name)
 );
 CREATE INDEX IF NOT EXISTS concept_vectors ON concepts(embedding_key) WHERE vector IS NULL;
 CREATE TRIGGER IF NOT EXISTS thoth_concepts_delete AFTER DELETE ON notes BEGIN
    DELETE FROM concept_runs WHERE note_id=OLD.id;
 END;
 CREATE TRIGGER IF NOT EXISTS thoth_runs_delete AFTER DELETE ON concept_runs BEGIN
    DELETE FROM concepts WHERE run_id=OLD.id;
 END;
`

type ConceptView struct {
	Name        string `json:"name"`
	Evidence    string `json:"evidence"`
	Abstraction string `json:"abstraction"`
	Heading     string `json:"heading"`
	Model       string `json:"model"`
	Embedded    bool   `json:"embedded"`
}

func (h *NotesHandler) NoteConcepts(noteID int) ([]ConceptView, error) {
	if err := h.store.open(); err != nil {
		return nil, err
	}
	rows, err := h.store.index.db.Query(`SELECT c.name,c.evidence,c.abstraction,p.heading,r.model,c.vector IS NOT NULL
 FROM concept_runs r JOIN concepts c ON c.run_id=r.id
 JOIN note_chunks p ON r.note_id=p.note_id AND r.source_hash=p.content_hash
 WHERE r.note_id=? GROUP BY r.id,c.name ORDER BY min(p.ordinal),c.name`, noteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ConceptView
	for rows.Next() {
		var v ConceptView
		if err := rows.Scan(&v.Name, &v.Evidence, &v.Abstraction, &v.Heading, &v.Model, &v.Embedded); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

type ConceptProgress struct {
	Total     int              `json:"total"`
	Completed int              `json:"completed"`
	Waiting   bool             `json:"waiting"`
	Inputs    []EmbeddingInput `json:"inputs"`
}

// The UI requests one passage at a time and can cancel the in-flight request.
// Scope zero means the user explicitly opted into notebook-wide extraction.
func (h *NotesHandler) AnalyzeNext(ctx context.Context, model string, scope int) (ConceptProgress, error) {
	provider, err := knowledge.LocalModel(model)
	if err != nil {
		return ConceptProgress{}, err
	}
	if err := h.store.open(); err != nil {
		return ConceptProgress{}, err
	}
	return h.store.index.analyze(ctx, provider, strings.TrimSpace(model), scope)
}

const sourceQuery = ` FROM note_chunks p JOIN indexing_jobs j ON j.note_id=p.note_id
 LEFT JOIN concept_runs r ON r.note_id=p.note_id AND r.source_hash=p.content_hash AND r.revision=?
 WHERE (?=0 OR p.note_id=?) AND j.indexed_version=?`

func (w *indexWorker) analyze(ctx context.Context, provider knowledge.Extractor, model string, scope int) (progress ConceptProgress, err error) {
	rev, err := provider.Revision(ctx)
	if err != nil {
		return progress, err
	}
	rev += "/" + semanticModel
	var p knowledge.Passage
	var jobID int64
	err = w.db.QueryRowContext(ctx, `SELECT j.id,p.note_id,p.ordinal,p.heading,p.body,p.content_hash`+sourceQuery+
		` AND r.id IS NULL ORDER BY j.id DESC,p.ordinal LIMIT 1`, rev, scope, scope, indexVersion).Scan(&jobID, &p.NoteID, &p.Ordinal, &p.Heading, &p.Body, &p.Hash)
	if err == nil {
		// The query is closed before inference. A user can save, delete or
		// continue searching while the model is processing this passage.
		var items []knowledge.Concept
		if len(strings.Fields(p.Body)) >= 3 {
			items, err = provider.ExtractConcepts(ctx, p)
			if err != nil {
				return progress, err
			}
		}
		if err = w.record(ctx, jobID, p, rev, model, knowledge.Supported(p.Body, items)); err != nil {
			return progress, err
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return progress, err
	}

	err = w.db.QueryRowContext(ctx, `SELECT count(*),count(id) FROM (SELECT p.note_id,p.content_hash,r.id`+sourceQuery+
		` GROUP BY p.note_id,p.content_hash)`, rev, scope, scope, indexVersion).Scan(&progress.Total, &progress.Completed)
	if err != nil {
		return progress, err
	}
	err = w.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM indexing_jobs WHERE (?=0 OR note_id=?) AND indexed_version<?)`, scope, scope, indexVersion).Scan(&progress.Waiting)
	if err != nil {
		return progress, err
	}
	rows, err := w.db.QueryContext(ctx, `SELECT c.embedding_key,c.name,c.abstraction FROM concepts c
    JOIN concept_runs r ON r.id=c.run_id JOIN note_chunks p ON p.note_id=r.note_id AND p.content_hash=r.source_hash
    WHERE c.vector IS NULL AND r.revision=? AND (?=0 OR r.note_id=?) GROUP BY c.embedding_key LIMIT ?`, rev, scope, scope, batchSize)
	if err != nil {
		return progress, err
	}
	defer rows.Close()
	for rows.Next() {
		var input EmbeddingInput
		var name, abstraction string
		if err := rows.Scan(&input.Hash, &name, &abstraction); err != nil {
			return progress, err
		}
		input.Text = conceptText(name, abstraction)
		progress.Inputs = append(progress.Inputs, input)
	}
	return progress, rows.Err()
}

func conceptText(name, abstraction string) string { return name + " — " + abstraction }

func conceptKey(c knowledge.Concept) string {
	return "concept:" + digest([]byte(semanticModel+"\x00"+conceptText(c.Name, c.Abstraction)))
}

func (w *indexWorker) record(ctx context.Context, jobID int64, p knowledge.Passage, rev, model string, items []knowledge.Concept) error {
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var current bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM indexing_jobs WHERE id=? AND note_id=?)", jobID, p.NoteID).Scan(&current); err != nil || !current {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM concept_runs WHERE note_id=? AND source_hash=?", p.NoteID, p.Hash); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, "INSERT INTO concept_runs(note_id,source_hash,revision,model) VALUES (?,?,?,?)", p.NoteID, p.Hash, rev, model)
	if err != nil {
		return err
	}
	run, err := result.LastInsertId()
	if err != nil {
		return err
	}
	for _, c := range items {
		key := conceptKey(c)
		if _, err := tx.ExecContext(ctx, `INSERT INTO concepts(run_id,name,evidence,abstraction,embedding_key) VALUES (?,?,?,?,?)`,
			run, c.Name, c.Evidence, c.Abstraction, key); err != nil {
			return err
		}
	}
	return tx.Commit()
}
