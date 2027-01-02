package backend

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"math"
	"regexp"
	"sort"
	"strings"

	"ThothNotes/backend/knowledge"
)

const (
	semanticModel = "all-MiniLM-L6-v2/b941bf19f1f12836/mean-v1"
	dimensions    = 384
	batchSize     = 8
	minSimilarity = 0.33
	maxMatches    = 10
)

type EmbeddingInput struct {
	Hash string `json:"hash"`
	Text string `json:"text"`
}

type EmbeddingBatch struct {
	Inputs   []EmbeddingInput `json:"inputs"`
	Indexing bool             `json:"indexing"`
}

type Embedding struct {
	Hash   string    `json:"hash"`
	Values []float32 `json:"values"`
}

type SemanticMatch struct {
	NoteID  int     `json:"note_id"`
	Heading string  `json:"heading"`
	Snippet string  `json:"snippet"`
	Score   float64 `json:"score"`
}

var sentenceBoundary = regexp.MustCompile(`[.!?]\s+|\n+`)

// Keep the full block as evidence alongside individual sentences and list
// items. Preserve punctuation and avoid splitting decimal numbers or IPs.
func semanticPassages(chunks []knowledge.Chunk) []knowledge.Chunk {
	seen := map[string]bool{}
	var out []knowledge.Chunk
	for _, c := range chunks {
		if strings.EqualFold(c.Body, "Pasted image") || strings.EqualFold(c.Body, "Image") {
			continue
		}
		add := func(body string) {
			hash := digest([]byte(semanticModel + "\x00" + c.Heading + "\x00" + body))
			if !seen[hash] {
				seen[hash] = true
				out = append(out, knowledge.Chunk{Heading: c.Heading, Body: body, Hash: hash})
			}
		}
		add(c.Body)
		start := 0
		for _, sep := range sentenceBoundary.FindAllStringIndex(c.Body, -1) {
			part := strings.TrimSpace(c.Body[start : sep[0]+1])
			if len(strings.Fields(part)) >= 4 {
				add(part)
			}
			start = sep[1]
		}
		if part := strings.TrimSpace(c.Body[start:]); len(strings.Fields(part)) >= 4 {
			add(part)
		}
	}
	return out
}

// Old rows are invisible as soon as the edit replaces indexing_jobs.id.
// Reattach unchanged hashes to the new job without recomputing their vectors.
func (j indexJob) syncPassages(ctx context.Context, tx *sql.Tx, passages []knowledge.Chunk) error {
	if _, err := tx.ExecContext(ctx, "UPDATE semantic_passages SET job_id=0 WHERE note_id=?", j.noteID); err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO semantic_passages(note_id,job_id,hash,heading,body)
        VALUES(?,?,?,?,?) ON CONFLICT(note_id,hash) DO UPDATE SET job_id=excluded.job_id`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, p := range passages {
		if _, err := stmt.ExecContext(ctx, j.noteID, j.id, p.Hash, p.Heading, p.Body); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, "DELETE FROM semantic_passages WHERE note_id=? AND job_id=0", j.noteID)
	return err
}

// Missing vectors are a persistent queue. Never hold the SQLite connection
// across a call to the WebView worker.
func (h *NotesHandler) PendingEmbeddings() (EmbeddingBatch, error) {
	var batch EmbeddingBatch
	if err := h.store.open(); err != nil {
		return batch, err
	}
	db := h.store.index.db
	if err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM indexing_jobs WHERE indexed_version < ?)", indexVersion).Scan(&batch.Indexing); err != nil {
		return batch, err
	}
	rows, err := db.Query(`SELECT p.hash,p.heading,p.body FROM semantic_passages p
        JOIN indexing_jobs j ON j.id=p.job_id AND j.note_id=p.note_id
        WHERE p.vector IS NULL AND j.indexed_version=? GROUP BY p.hash LIMIT ?`, indexVersion, batchSize)
	if err != nil {
		return batch, err
	}
	defer rows.Close()
	for rows.Next() {
		var input EmbeddingInput
		var heading string
		if err := rows.Scan(&input.Hash, &heading, &input.Text); err != nil {
			return batch, err
		}
		if heading != "" && heading != input.Text {
			input.Text = heading + " — " + input.Text
		}
		batch.Inputs = append(batch.Inputs, input)
	}
	return batch, rows.Err()
}

func normalized(values []float32) ([]float32, error) {
	if len(values) != dimensions {
		return nil, errors.New("unexpected embedding size")
	}
	var sum float64
	for _, x := range values {
		sum += float64(x) * float64(x)
	}
	if sum == 0 || math.IsNaN(sum) || math.IsInf(sum, 0) {
		return nil, errors.New("invalid embedding")
	}
	norm := math.Sqrt(sum)
	v := make([]float32, dimensions)
	for i, x := range values {
		v[i] = float32(float64(x) / norm)
	}
	return v, nil
}

func (h *NotesHandler) SaveEmbeddings(batch []Embedding) error {
	if len(batch) > batchSize {
		return errors.New("embedding batch too large")
	}
	if err := h.store.open(); err != nil {
		return err
	}
	tx, err := h.store.index.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, item := range batch {
		v, err := normalized(item.Values)
		if err != nil {
			return err
		}
		blob := make([]byte, dimensions*4)
		for i, x := range v {
			binary.LittleEndian.PutUint32(blob[i*4:], math.Float32bits(x))
		}
		// A stale batch cannot recreate a removed passage or change an existing vector.
		update := "UPDATE semantic_passages SET vector=? WHERE hash=? AND vector IS NULL"
		if strings.HasPrefix(item.Hash, "concept:") {
			update = "UPDATE concepts SET vector=? WHERE embedding_key=? AND vector IS NULL"
		}
		if _, err := tx.Exec(update, blob, item.Hash); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Exact cosine search on normalized vectors. Filter Important before ranking,
// and keep only the strongest piece of evidence per note.
func (h *NotesHandler) SemanticSearch(query []float32, important bool) ([]SemanticMatch, error) {
	q, err := normalized(query)
	if err != nil {
		return nil, err
	}
	if err := h.store.open(); err != nil {
		return nil, err
	}
	rows, err := h.store.index.db.Query(`SELECT p.note_id,p.heading,p.body,p.vector
        FROM semantic_passages p
        JOIN indexing_jobs j ON j.id=p.job_id AND j.note_id=p.note_id
        JOIN notes n ON n.id=p.note_id
        WHERE j.indexed_version=? AND p.vector IS NOT NULL AND (?=0 OR n.important=1)`, indexVersion, important)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	best := map[int]SemanticMatch{}
	for rows.Next() {
		var m SemanticMatch
		var blob sql.RawBytes
		if err := rows.Scan(&m.NoteID, &m.Heading, &m.Snippet, &blob); err != nil {
			return nil, err
		}
		if len(blob) != dimensions*4 {
			continue
		}
		for i, x := range q {
			m.Score += float64(x) * float64(math.Float32frombits(binary.LittleEndian.Uint32(blob[i*4:])))
		}
		prior := best[m.NoteID]
		if m.Score >= minSimilarity && (m.Score > prior.Score || (m.Score == prior.Score && m.Snippet < prior.Snippet)) {
			best[m.NoteID] = m
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	matches := make([]SemanticMatch, 0, len(best))
	for _, m := range best {
		matches = append(matches, m)
	}
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].Score == matches[j].Score {
			return matches[i].NoteID < matches[j].NoteID
		}
		return matches[i].Score > matches[j].Score
	})
	return matches[:min(len(matches), maxMatches)], nil
}
