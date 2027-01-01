package knowledge

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOllamaSchemaAndEvidence(t *testing.T) {
	const quote = "A counter reveals gaps in telemetry."
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tags" {
			fmt.Fprint(w, `{"models":[{"name":"qwen3:4b","digest":"123","details":{"format":"gguf"}}]}`)
			return
		}
		var req map[string]any
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		if r.URL.Path != "/api/chat" || req["think"] != false || req["stream"] != false || req["format"] == nil || req["model"] != "qwen3:4b" {
			t.Error(req)
		}
		out := `{"concepts":[{"name":"Counter","evidence":"A counter reveals gaps in telemetry.","abstraction":"Use ordered identifiers."},{"name":"Recovery","evidence":"All gaps are recovered.","abstraction":"Recover data."}]}`
		json.NewEncoder(w).Encode(map[string]any{"done": true, "message": map[string]string{"content": out}})
	}))
	defer srv.Close()
	o, err := LocalModel("qwen3:4b")
	if err != nil {
		t.Fatal(err)
	}
	o.endpoint = srv.URL
	if _, err = o.Revision(t.Context()); err != nil {
		t.Fatal(err)
	}
	items, err := o.ExtractConcepts(t.Context(), Passage{Chunk: Chunk{Body: quote}})
	if err != nil {
		t.Fatal(err)
	}
	if kept := Supported(quote, items); len(kept) != 1 || kept[0].Name != "Counter" {
		t.Fatal(kept)
	}
}
func TestOllamaRejectsRemoteAndTruncatedOutput(t *testing.T) {
	for _, name := range []string{"qwen3:4b-cloud", "https://example.org", ""} {
		if _, err := LocalModel(name); err == nil {
			t.Fatal(name)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tags" {
			fmt.Fprint(w, `{"models":[{"name":"custom:tag","digest":"123","remote_host":"https://example.org","details":{"format":"gguf"}}]}`)
		} else {
			fmt.Fprint(w, `{"done":true,"done_reason":"length","message":{"content":"{\\"concepts\\":[]}"}}`)
		}
	}))
	defer srv.Close()
	o, _ := LocalModel("custom:tag")
	o.endpoint = srv.URL
	if _, err := o.Revision(t.Context()); err == nil {
		t.Fatal("accepted remote model")
	}
	if _, err := o.ExtractConcepts(t.Context(), Passage{}); err == nil {
		t.Fatal("accepted truncated result")
	}
}
