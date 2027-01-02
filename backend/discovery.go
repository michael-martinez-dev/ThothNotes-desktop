package backend

import (
	"context"
	"database/sql"
	"encoding/binary"
	"math"
	"regexp"
	"sort"
	"strings"

	"ThothNotes/backend/knowledge"
)

type DiscoveryResult struct {
	Ready    bool             `json:"ready"`
	Others   bool             `json:"others"`
	Indexing bool             `json:"indexing"`
	Matches  []DiscoveryMatch `json:"matches"`
}

type DiscoveryMatch struct {
	NoteID int         `json:"note_id"`
	Here   ConceptView `json:"here"`
	There  ConceptView `json:"there"`
	score  float64
}

type indexedConcept struct {
	noteID int
	view   ConceptView
	vector [dimensions]float32
	terms  map[string]bool
}

var discoveryWords = regexp.MustCompile(`[\p{L}\p{N}]+`)

// For borderline similarities require some overlap in the explanations
// beyond the labels. Strong paraphrases need no exact words in common.
func explanationTerms(c ConceptView) map[string]bool {
	terms := make(map[string]bool)
	for _, word := range discoveryWords.FindAllString(strings.ToLower(c.Abstraction), -1) {
		if len(word) < 5 {
			continue
		}
		switch word {
		case "using", "which", "their", "where", "these", "those", "through", "between", "without", "based", "allows", "system", "process", "method", "other", "about", "there":
			continue
		}
		terms[word] = true
	}
	for _, word := range discoveryWords.FindAllString(strings.ToLower(c.Name), -1) {
		delete(terms, word)
	}
	return terms
}

func connectionScore(a, b *indexedConcept) float64 {
	var score float64
	for i, x := range a.vector {
		score += float64(x) * float64(b.vector[i])
	}
	if score < 0.52 || math.IsNaN(score) || score > 1.00001 || strings.EqualFold(a.view.Evidence, b.view.Evidence) {
		return 0
	}
	if score >= 0.62 {
		return score
	}
	for term := range a.terms {
		if b.terms[term] {
			return score
		}
	}
	return 0
}

// Reuse only current passage evidence and compatible MiniLM vectors. Repeated
// headings/passages can share a run, so match each concept only once.
const discoveryQuery = `SELECT r.note_id,c.name,c.abstraction,c.evidence,r.model,c.vector,
    (SELECT p.heading FROM note_chunks p WHERE p.note_id=r.note_id
     AND p.content_hash=r.source_hash ORDER BY p.ordinal LIMIT 1)
    FROM concept_runs r JOIN concepts c ON c.run_id=r.id
    JOIN indexing_jobs j ON j.note_id=r.note_id
    WHERE j.indexed_version=? AND c.vector IS NOT NULL
    AND substr(r.revision,-length(?))=? AND r.note_id `

// Compare the selected note with the rest of the notebook in one snapshot.
// Keep only its vectors and each other note's strongest pair in memory.
func (h *NotesHandler) Discover(ctx context.Context, noteID int) (DiscoveryResult, error) {
	var result DiscoveryResult
	if err := h.store.open(); err != nil {
		return result, err
	}
	tx, err := h.store.index.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM indexing_jobs WHERE indexed_version<? AND attempts=0)`, indexVersion).Scan(&result.Indexing); err != nil {
		return result, err
	}
	var source []indexedConcept
	best := map[int]DiscoveryMatch{}
	for _, comparison := range []string{"= ?", "<> ?"} {
		rows, err := tx.QueryContext(ctx, discoveryQuery+comparison+" ORDER BY r.note_id,r.source_hash,c.name", indexVersion, "/"+semanticModel, "/"+semanticModel, noteID)
		if err != nil {
			return result, err
		}
		for rows.Next() {
			var c indexedConcept
			var blob sql.RawBytes
			var heading sql.NullString
			v := &c.view
			if err := rows.Scan(&c.noteID, &v.Name, &v.Abstraction, &v.Evidence, &v.Model, &blob, &heading); err != nil {
				rows.Close()
				return result, err
			}
			if !heading.Valid || len(blob) != dimensions*4 {
				continue
			}
			v.Heading = heading.String
			v.Embedded = true
			for i := range c.vector {
				c.vector[i] = math.Float32frombits(binary.LittleEndian.Uint32(blob[i*4:]))
			}
			c.terms = explanationTerms(*v)
			if c.noteID == noteID {
				source = append(source, c)
				result.Ready = true
				continue
			}
			result.Others = true
			for i := range source {
				if score := connectionScore(&source[i], &c); score > best[c.noteID].score {
					best[c.noteID] = DiscoveryMatch{NoteID: c.noteID, Here: source[i].view, There: *v, score: score}
				}
			}
		}
		if err := rows.Err(); err != nil {
			return result, err
		}
		if !result.Ready {
			return result, nil
		}
	}
	for _, m := range best {
		result.Matches = append(result.Matches, m)
	}
	sort.Slice(result.Matches, func(i, j int) bool {
		a, b := result.Matches[i], result.Matches[j]
		if a.score == b.score {
			return a.NoteID < b.NoteID
		}
		return a.score > b.score
	})
	result.Matches = result.Matches[:min(3, len(result.Matches))]
	return result, nil
}

// An explicit comparison uses just the two quotes visible on the card.
// Never hold a notebook connection while waiting for local inference.
func (h *NotesHandler) ExplainDiscovery(ctx context.Context, model, here, there string) (knowledge.Comparison, error) {
	o, err := knowledge.LocalModel(model)
	if err != nil {
		return knowledge.Comparison{}, err
	}
	if _, err = o.Revision(ctx); err != nil {
		return knowledge.Comparison{}, err
	}
	return o.Compare(ctx, here, there)
}
