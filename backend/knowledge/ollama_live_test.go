package knowledge

import (
	"os"
	"testing"
)

// Opt-in only. This fixed example never reads a user's notebook.
func TestLocalOllama(t *testing.T) {
	model := os.Getenv("THOTH_TEST_OLLAMA")
	if model == "" {
		t.Skip("set THOTH_TEST_OLLAMA to an installed local model tag")
	}
	o, err := LocalModel(model)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if _, err = o.Revision(ctx); err != nil {
		t.Fatal(err)
	}
	p := Passage{Chunk: Chunk{Heading: "Telemetry", Body: "A ground station receives satellite telemetry frames. Occasionally frames arrive out of order or are missing entirely. Sequence numbers allow the receiver to identify gaps in the transmission."}}
	proposed, err := o.ExtractConcepts(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	items := Supported(p.Body, proposed)
	if len(items) == 0 {
		t.Fatalf("no supported concepts from %+v", proposed)
	}
	t.Logf("%+v", items)
}
