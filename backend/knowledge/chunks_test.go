package knowledge

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestMarkdown(t *testing.T) {
	source := "Network\n=======\n## TCP\nRead **bytes** from a [socket](https://example.com).\n\n" +
		"![Stream boundaries](thoth-asset://" + strings.Repeat("a", 64) + " \"width=320\")\n\n" +
		"~~~sh\n# not a heading\necho bytes\n~~~\n\n## UDP\n- packet one\n- packet two\n\n# Appendix"
	got := Split("Example", "Summary", source)
	want := [][2]string{
		{"", "Summary"},
		{"Network / TCP", "Read bytes from a socket."},
		{"Network / TCP", "Stream boundaries"},
		{"Network / TCP", "# not a heading\necho bytes"},
		{"Network / UDP", "packet one\npacket two"},
		{"Appendix", "Appendix"},
	}
	if len(got) != len(want) {
		t.Fatalf("chunks: %+v", got)
	}
	for i, w := range want {
		if got[i].Heading != w[0] || got[i].Body != w[1] || len(got[i].Hash) != 64 {
			t.Errorf("chunk %d: %+v", i, got[i])
		}
	}
}

func TestChunkBoundaries(t *testing.T) {
	long := strings.Repeat("🌍", maxRunes*2+3)
	got := Split("", "", long)
	var rebuilt strings.Builder
	for _, c := range got {
		if !utf8.ValidString(c.Body) || utf8.RuneCountInString(c.Body) > maxRunes {
			t.Fatal("invalid split")
		}
		rebuilt.WriteString(c.Body)
	}
	if rebuilt.String() != long {
		t.Fatal("lost text")
	}
	if len(Split("", " ", "")) != 0 {
		t.Fatal("indexed empty note")
	}
	if c := Split("Title", "", ""); len(c) != 1 || c[0].Body != "Title" {
		t.Fatal(c)
	}
	before := Split("", "", "# TCP\nStable\n\nOld")
	after := Split("", "", "# TCP\nNew\n\nStable")
	if len(before) != 2 || len(after) != 2 || before[0].Hash != after[1].Hash || before[1].Hash == after[0].Hash {
		t.Fatal("hash did not follow passage text")
	}
}

// Validate the evaluation corpus now. Retrieval quality is measured once
// an embedding provider is available, never inferred from a parser test.
func TestEvaluationNotebook(t *testing.T) {
	data, err := os.ReadFile("testdata/notebook.json")
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		Notes map[string]string
		Pairs []struct{ Source, Target, Relation string }
	}
	if err := json.Unmarshal(data, &corpus); err != nil {
		t.Fatal(err)
	}
	for title, content := range corpus.Notes {
		if len(Split("", "", content)) == 0 {
			t.Errorf("no passages for %q", title)
		}
	}
	seen := map[string]bool{}
	for _, pair := range corpus.Pairs {
		if corpus.Notes[pair.Source] == "" || corpus.Notes[pair.Target] == "" || pair.Source == pair.Target {
			t.Errorf("bad pair %+v", pair)
		}
		seen[pair.Relation] = true
	}
	for _, label := range []string{"mechanism", "domain-only", "foundation", "application", "dependency", "unrelated"} {
		if !seen[label] {
			t.Errorf("missing %s case", label)
		}
	}
}
