// Package knowledge derives searchable passages without modifying source notes.
package knowledge

import "context"

// Embedder returns one vector per input, in order. A future cache must
// include ModelID (including revision) alongside the passage hash.
type Embedder interface {
	ModelID() string
	Dimensions() int
	Embed(ctx context.Context, texts []string) ([][]float32, error)
}

type Passage struct {
	NoteID  int64
	Ordinal int
	Chunk
}

type Concept struct {
	Name        string `json:"name"`
	Evidence    string `json:"evidence"`
	Abstraction string `json:"abstraction"`
}

type Connection struct {
	Target                  Passage
	Explanation, Limitation string
}

// A successful empty extraction is cacheable. Revisions must identify
// the model weights and prompt that produced an extraction.
type Extractor interface {
	Revision(ctx context.Context) (string, error)
	ExtractConcepts(ctx context.Context, source Passage) ([]Concept, error)
}

type Reasoner interface {
	Extractor
	Discover(ctx context.Context, source Passage, candidates []Passage) ([]Connection, error)
}
