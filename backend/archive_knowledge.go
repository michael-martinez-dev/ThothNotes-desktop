package backend

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"math"
	"strings"

	"ThothNotes/backend/knowledge"
	"gorm.io/gorm"
)

const (
	knowledgePath = "knowledge.json"
	maxKnowledge  = 64 << 20
)

// Keys are note UUIDs, then hashes computed from the original text. Database
// IDs, job IDs, embedding keys and chunk bodies never leave the source.
type portableKnowledge struct {
	Index   int                       `json:"index"`
	Encoder string                    `json:"encoder"`
	Notes   map[string]*noteKnowledge `json:"notes"`
}

type noteKnowledge struct {
	fills    map[string]map[string][]byte
	Runs     map[string]portableRun `json:"runs,omitempty"`
	Passages map[string][]byte      `json:"passages,omitempty"`
}

type portableRun struct {
	Model    string            `json:"model"`
	Revision string            `json:"revision"`
	Concepts []portableConcept `json:"concepts"`
}

type portableConcept struct {
	knowledge.Concept
	Vector []byte `json:"vector,omitempty"`
}

// Query only current jobs, including completed passages with zero concepts.
// SQLite invalidates old chunks synchronously on edits.
func savedKnowledge(tx *gorm.DB, uuid string) (*noteKnowledge, error) {
	k := &noteKnowledge{Runs: map[string]portableRun{}, Passages: map[string][]byte{}}
	rows, err := tx.Raw(`SELECT r.source_hash,r.model,r.revision,c.name,c.abstraction,c.evidence,c.vector
        FROM note_identity i JOIN indexing_jobs j ON j.note_id=i.note_id
        JOIN concept_runs r ON r.note_id=i.note_id LEFT JOIN concepts c ON c.run_id=r.id
        WHERE i.uuid=? AND j.indexed_version=? AND EXISTS
        (SELECT 1 FROM note_chunks p WHERE p.note_id=r.note_id AND p.content_hash=r.source_hash)
        ORDER BY r.id,c.name`, uuid, indexVersion).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var hash, model, rev string
		var name, abstraction, evidence sql.NullString
		var vector []byte
		if err := rows.Scan(&hash, &model, &rev, &name, &abstraction, &evidence, &vector); err != nil {
			return nil, err
		}
		if !strings.HasSuffix(rev, "/"+semanticModel) {
			continue
		}
		run := k.Runs[hash]
		run.Model, run.Revision = model, rev
		if name.Valid {
			run.Concepts = append(run.Concepts, portableConcept{knowledge.Concept{Name: name.String, Abstraction: abstraction.String, Evidence: evidence.String}, vector})
		}
		k.Runs[hash] = run
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = tx.Raw(`SELECT p.hash,p.vector FROM note_identity i JOIN indexing_jobs j ON j.note_id=i.note_id
        JOIN semantic_passages p ON p.note_id=i.note_id AND p.job_id=j.id
        WHERE i.uuid=? AND j.indexed_version=? AND p.vector IS NOT NULL`, uuid, indexVersion).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var hash string
		var vector []byte
		if err := rows.Scan(&hash, &vector); err != nil {
			return nil, err
		}
		k.Passages[hash] = vector
	}
	return k, rows.Err()
}

func encodeKnowledge(tx *gorm.DB, notes []portableNote, r *ArchiveReport) ([]byte, error) {
	// Encode one note at a time to avoid keeping a second notebook of vectors
	// in memory while compressing the backup.
	var buf bytes.Buffer
	buf.WriteString(`{"index":`)
	version, _ := json.Marshal(indexVersion)
	buf.Write(version)
	buf.WriteString(`,"encoder":`)
	encoder, _ := json.Marshal(semanticModel)
	buf.Write(encoder)
	buf.WriteString(`,"notes":{`)
	first := true
	for _, n := range notes {
		k, err := savedKnowledge(tx, n.UUID)
		if err != nil {
			return nil, err
		}
		if len(k.Runs)+len(k.Passages) == 0 {
			continue
		}
		if !first {
			buf.WriteByte(',')
		}
		first = false
		key, _ := json.Marshal(n.UUID)
		buf.Write(key)
		buf.WriteByte(':')
		if err := json.NewEncoder(&buf).Encode(k); err != nil {
			return nil, err
		}
		if buf.Len()+2 > maxKnowledge {
			return nil, errors.New("analysis exceeds 64 MiB. Turn off Include analysis to save notes and images")
		}
		k.count(r)
	}
	if first {
		return nil, nil
	}
	buf.WriteString("}}")
	return buf.Bytes(), nil
}

func validVector(b []byte) bool {
	if len(b) != dimensions*4 {
		return false
	}
	var norm float64
	for i := 0; i < len(b); i += 4 {
		v := float64(math.Float32frombits(binary.LittleEndian.Uint32(b[i:])))
		norm += v * v
	}
	return math.Abs(norm-1) < 0.0001
}

func (a *openedArchive) decodeKnowledge(data []byte) error {
	var k portableKnowledge
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(&k) != nil || d.Decode(new(any)) != io.EOF || k.Notes == nil || k.Index <= 0 || k.Encoder == "" {
		return errors.New("invalid notebook analysis")
	}
	if k.Index != indexVersion || k.Encoder != semanticModel {
		a.incompatible = true
		return nil
	}
	remaining := len(k.Notes)
	for _, n := range a.Notes {
		saved, ok := k.Notes[n.UUID]
		if !ok {
			continue
		}
		if saved == nil || !saved.validFor(n) {
			return errors.New("analysis failed passage or embedding verification")
		}
		remaining--
	}
	if remaining != 0 {
		return errors.New("analysis references an unknown note")
	}
	a.analysis = k.Notes
	return nil
}

// Match evidence against the same Markdown parser used for local extraction.
// Do not accept archive-provided IDs, headings or cache keys.
func (k *noteKnowledge) validFor(n portableNote) bool {
	chunks := knowledge.Split(n.Title, n.Summary, n.Content)
	bodies := map[string]string{}
	for _, p := range chunks {
		bodies[p.Hash] = p.Body
	}
	for hash, run := range k.Runs {
		body, ok := bodies[hash]
		if !ok || len(run.Concepts) > 2 || run.Model == "" || len(run.Model) > 120 || len(run.Revision) > 512 || !strings.HasSuffix(run.Revision, "/"+semanticModel) {
			return false
		}
		items := make([]knowledge.Concept, 0, len(run.Concepts))
		for _, c := range run.Concepts {
			if c.Vector != nil && !validVector(c.Vector) {
				return false
			}
			items = append(items, c.Concept)
		}
		checked := knowledge.Supported(body, items)
		if len(checked) != len(items) {
			return false
		}
		for i, item := range items {
			if checked[i] != item {
				return false
			}
		}
	}
	hashes := map[string]bool{}
	for _, p := range semanticPassages(chunks) {
		hashes[p.Hash] = true
	}
	for hash, vector := range k.Passages {
		if !hashes[hash] || !validVector(vector) {
			return false
		}
	}
	return true
}

func (k *noteKnowledge) count(r *ArchiveReport) {
	for _, values := range k.fills {
		r.Vectors += len(values)
	}
	r.Runs += len(k.Runs)
	r.Vectors += len(k.Passages)
	for _, run := range k.Runs {
		r.Concepts += len(run.Concepts)
		for _, c := range run.Concepts {
			if c.Vector != nil {
				r.Vectors++
			}
		}
	}
}

// Only fill holes. A local analysis may intentionally use a different model.
// Build a new delta on each preview and confirmation, leaving the archive intact.
func (k *noteKnowledge) missing(local *noteKnowledge) *noteKnowledge {
	delta := &noteKnowledge{Runs: map[string]portableRun{}, Passages: map[string][]byte{}, fills: map[string]map[string][]byte{}}
	for hash, run := range k.Runs {
		prior, ok := local.Runs[hash]
		if !ok {
			delta.Runs[hash] = run
			continue
		}
		if prior.Revision != run.Revision || prior.Model != run.Model {
			continue
		}
		for _, c := range run.Concepts {
			for _, p := range prior.Concepts {
				if c.Concept == p.Concept && c.Vector != nil && p.Vector == nil {
					if delta.fills[hash] == nil {
						delta.fills[hash] = map[string][]byte{}
					}
					delta.fills[hash][c.Name] = c.Vector
				}
			}
		}
	}
	for hash, vector := range k.Passages {
		if local.Passages[hash] == nil {
			delta.Passages[hash] = vector
		}
	}
	return delta
}

func (k *noteKnowledge) restore(tx *gorm.DB, n portableNote, uuid string) error {
	if k == nil || len(k.Runs)+len(k.Passages)+len(k.fills) == 0 {
		return nil
	}
	var job indexJob
	var version int
	if err := tx.Raw(`SELECT j.id,j.note_id,j.indexed_version FROM indexing_jobs j
        JOIN note_identity i ON i.note_id=j.note_id WHERE i.uuid=?`, uuid).Row().Scan(&job.id, &job.noteID, &version); err != nil {
		return err
	}
	if version < indexVersion {
		chunks := knowledge.Split(n.Title, n.Summary, n.Content)
		if err := job.publishTx(context.Background(), tx.Statement.ConnPool, chunks, semanticPassages(chunks)); err != nil {
			return err
		}
	}
	for hash, run := range k.Runs {
		var id int64
		err := tx.Raw(`INSERT INTO concept_runs(note_id,source_hash,revision,model) VALUES(?,?,?,?)
            ON CONFLICT(note_id,source_hash) DO NOTHING RETURNING id`, job.noteID, hash, run.Revision, run.Model).Row().Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		for _, c := range run.Concepts {
			if err := tx.Exec(`INSERT INTO concepts(run_id,name,evidence,abstraction,embedding_key,vector) VALUES(?,?,?,?,?,?)`,
				id, c.Name, c.Evidence, c.Abstraction, conceptKey(c.Concept), c.Vector).Error; err != nil {
				return err
			}
		}
	}
	for hash, items := range k.fills {
		for name, vector := range items {
			if err := tx.Exec(`UPDATE concepts SET vector=? WHERE run_id=(SELECT id FROM concept_runs WHERE note_id=? AND source_hash=?) AND name=? AND vector IS NULL`, vector, job.noteID, hash, name).Error; err != nil {
				return err
			}
		}
	}
	for hash, vector := range k.Passages {
		if err := tx.Exec("UPDATE semantic_passages SET vector=? WHERE job_id=? AND hash=? AND vector IS NULL", vector, job.id, hash).Error; err != nil {
			return err
		}
	}
	return nil
}
