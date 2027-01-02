package knowledge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"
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

// Use the real client's timeout policy and a fake clock so this regression
// doesn't require waiting for a phone or for several real minutes in CI.
type delayedOllama time.Duration

func (d delayedOllama) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		defer r.Body.Close()
	}
	select {
	case <-r.Context().Done():
		return nil, r.Context().Err()
	case <-time.After(time.Duration(d)):
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"done":true,"message":{"content":"{\"concepts\":[]}"}}`)),
		}, nil
	}
}

func TestOllamaRequestDeadlines(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o, err := LocalModel("qwen3:4b")
		if err != nil {
			t.Fatal(err)
		}
		client := *o.client
		o.client = &client
		client.Transport = delayedOllama(125 * time.Second)
		start := time.Now()
		if _, err := o.Revision(t.Context()); err == nil || !strings.Contains(err.Error(), "list local models") || time.Since(start) != 15*time.Second {
			t.Fatalf("model list after %s: %v", time.Since(start), err)
		}
		if _, err := o.ExtractConcepts(t.Context(), Passage{}); err != nil {
			t.Fatalf("slow chat should finish: %v", err)
		}
		client.Transport = delayedOllama(time.Hour)
		start = time.Now()
		if _, err := o.ExtractConcepts(t.Context(), Passage{}); err == nil || !strings.Contains(err.Error(), "20 minutes") || time.Since(start) != 20*time.Minute {
			t.Fatalf("stalled chat after %s: %v", time.Since(start), err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		start = time.Now()
		time.AfterFunc(time.Second, cancel)
		if _, err := o.ExtractConcepts(ctx, Passage{}); !errors.Is(err, context.Canceled) || time.Since(start) != time.Second {
			t.Fatalf("Stop after %s: %v", time.Since(start), err)
		}
	})
}

func TestOllamaServerAndConnectionErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "private model output", http.StatusInternalServerError)
	}))
	defer srv.Close()
	o, _ := LocalModel("qwen3:4b")
	o.endpoint = srv.URL
	if _, err := o.ExtractConcepts(t.Context(), Passage{}); err == nil || !strings.Contains(err.Error(), "HTTP 500") || strings.Contains(err.Error(), "private") {
		t.Fatalf("server error: %v", err)
	}
	srv.Close()
	if _, err := o.Revision(t.Context()); err == nil || !strings.Contains(err.Error(), "Cannot connect") {
		t.Fatalf("offline: %v", err)
	}
}

func TestComparisonIsBoundedAndCanAbstain(t *testing.T) {
	for _, tc := range []struct {
		reply          string
		invalid, empty bool
	}{
		{`{"explanation":"Both identify gaps.","limitation":"Only one tracks bytes."}`, false, false},
		{`{"explanation":"","limitation":""}`, false, true},
		{`{"explanation":"Both identify gaps."}`, true, false},
		{`{"explanation":"Identical.","limitation":""}`, true, false},
		{`not JSON`, true, false},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req struct {
				Messages      []struct{ Content string }
				Think, Stream bool
				Options       struct {
					Limit int `json:"num_predict"`
				}
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Think || req.Stream || req.Options.Limit != 192 || len(req.Messages) != 2 || req.Messages[1].Content != `{"here":"First passage.","there":"Second passage."}` {
				t.Error("unexpected comparison request", err)
			}
			json.NewEncoder(w).Encode(map[string]any{"done": true, "message": map[string]string{"content": tc.reply}})
		}))
		o, _ := LocalModel("test:1")
		o.endpoint = srv.URL
		got, err := o.Compare(t.Context(), "First passage.", "Second passage.")
		srv.Close()
		if (err != nil) != tc.invalid || (err == nil && (got.Explanation == "") != tc.empty) {
			t.Errorf("%q: %+v, %v", tc.reply, got, err)
		}
	}
}
