package gemini

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/goloop/ai"
)

// Output tokens are everything the model produced: thinking is billed as
// output and reported beside the answer, not inside it.
func TestUsageCountsThinking(t *testing.T) {
	const usage = `"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":20,"thoughtsTokenCount":300,"totalTokenCount":330}`
	var paths []string
	c, done := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if strings.Contains(r.URL.Path, "stream") {
			io.WriteString(w, `data: {"candidates":[{"content":{"parts":[{"text":"hi"}]},"finishReason":"STOP"}],`+usage+"}\n\n")
			return
		}
		io.WriteString(w, `{"candidates":[{"content":{"parts":[{"text":"plan","thought":true},{"text":"hi"}]},"finishReason":"STOP"}],`+usage+`}`)
	})
	defer done()

	// The model is named the way the API lists it.
	req := &ai.Request{Model: "models/gemini-x", Messages: []ai.Message{ai.UserText("hi")}}
	resp, err := c.Generate(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Usage.InputTokens != 10 || resp.Usage.OutputTokens != 320 || resp.Text() != "hi" {
		t.Fatalf("usage %+v, text %q", resp.Usage, resp.Text())
	}
	var streamed *ai.Usage
	for chunk, err := range c.Stream(context.Background(), req) {
		if err != nil {
			t.Fatal(err)
		}
		if chunk.Done {
			streamed = chunk.Usage
		}
	}
	if streamed == nil || streamed.OutputTokens != 320 {
		t.Fatalf("stream usage %+v", streamed)
	}

	native, err := c.GenerateContent(context.Background(), "gemini-x", &GenerateRequest{})
	if err != nil || native.Text() != "hi" {
		t.Fatalf("native text %q, %v", native.Text(), err)
	}
	if _, err := c.CountTokens(context.Background(), "models/gemini-x", &GenerateRequest{}); err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		if !strings.HasPrefix(p, "/models/gemini-x:") {
			t.Errorf("path %q", p)
		}
	}
}

// The native stream reports a stream that stopped before its end, and a
// missing request, the way the shared one does.
func TestNativeStreamDetectsTruncation(t *testing.T) {
	body := "data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"a\"}]}}]}\n\n"
	c, done := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, body) })
	defer done()

	var last error
	events := 0
	for _, err := range c.StreamGenerateContent(context.Background(), "m", &GenerateRequest{}) {
		last = err
		events++
	}
	if events != 2 || !errors.Is(last, io.ErrUnexpectedEOF) {
		t.Fatalf("%d events, last error %v", events, last)
	}

	body = "data: {\"promptFeedback\":{\"blockReason\":\"SAFETY\"}}\n\n"
	for _, err := range c.StreamGenerateContent(context.Background(), "m", &GenerateRequest{}) {
		if err != nil {
			t.Fatalf("a refused prompt is a finished stream: %v", err)
		}
	}

	for _, err := range c.StreamGenerateContent(context.Background(), "m", nil) {
		if !errors.Is(err, ai.ErrNoRequest) {
			t.Fatalf("nil request: %v", err)
		}
	}
	if _, err := c.GenerateContent(context.Background(), "m", nil); !errors.Is(err, ai.ErrNoRequest) {
		t.Fatalf("nil request: %v", err)
	}
	if _, err := c.EmbedContent(context.Background(), "m", nil); !errors.Is(err, ai.ErrNoRequest) {
		t.Fatalf("nil request: %v", err)
	}
}

// Embed returns one vector for each input or an error, never fewer.
func TestEmbedChecksTheCount(t *testing.T) {
	var path, body string
	c, done := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		path, body = r.URL.Path, string(raw)
		io.WriteString(w, `{"embeddings":[{"values":[0.1,0.2]}]}`)
	})
	defer done()

	if _, err := c.Embed(context.Background(), "models/embed-x", "one", "two"); err == nil || !strings.Contains(err.Error(), "expected 2 embeddings, got 1") {
		t.Fatalf("error %v", err)
	}
	if path != "/models/embed-x:batchEmbedContents" || strings.Contains(body, "models/models/") || !strings.Contains(body, `"model":"models/embed-x"`) {
		t.Fatalf("path %q, body %s", path, body)
	}
	vecs, err := c.Embed(context.Background(), "embed-x", "one")
	if err != nil || len(vecs) != 1 || len(vecs[0]) != 2 {
		t.Fatalf("vectors %v, %v", vecs, err)
	}
}
