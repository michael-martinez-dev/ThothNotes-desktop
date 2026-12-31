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
	Name, Evidence string
}

type Connection struct {
	Target                  Passage
	Explanation, Limitation string
}

// Reasoner may return no concepts or connections for weak evidence.
// Neither provider is required to save or index notes.
type Reasoner interface {
	ExtractConcepts(ctx context.Context, source Passage) ([]Concept, error)
	Discover(ctx context.Context, source Passage, candidates []Passage) ([]Connection, error)
}
