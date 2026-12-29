package gemini

import (
	"context"
	"errors"
	"fmt"

	"github.com/goloop/ai"
)

// EmbedRequest is the native embedContent request body.
type EmbedRequest struct {
	Content              Content `json:"content"`
	TaskType             string  `json:"taskType,omitempty"`
	Title                string  `json:"title,omitempty"`
	OutputDimensionality int     `json:"outputDimensionality,omitempty"`
}

// Embedding is a single embedding vector.
type Embedding struct {
	Values []float64 `json:"values"`
}

// EmbedContent embeds a single request with the given model.
func (c *Client) EmbedContent(
	ctx context.Context,
	model string,
	req *EmbedRequest,
) (*Embedding, error) {
	var out struct {
		Embedding Embedding `json:"embedding"`
	}
	if req == nil {
		return nil, ai.ErrNoRequest
	}
	path := modelPath(model) + ":embedContent"
	if err := c.postJSON(ctx, path, req, &out); err != nil {
		return nil, err
	}
	if len(out.Embedding.Values) == 0 {
		return nil, errors.New("gemini: the response carries no embedding")
	}
	return &out.Embedding, nil
}

// Embed embeds one or more plain-text inputs and returns their vectors in
// order, using a single batchEmbedContents call.
func (c *Client) Embed(
	ctx context.Context,
	model string,
	texts ...string,
) ([][]float64, error) {
	type item struct {
		Model   string  `json:"model"`
		Content Content `json:"content"`
	}
	reqs := make([]item, len(texts))
	for i, t := range texts {
		reqs[i] = item{
			Model:   modelPath(model)[1:],
			Content: Content{Parts: []Part{{Text: t}}},
		}
	}

	var out struct {
		Embeddings []Embedding `json:"embeddings"`
	}
	body := struct {
		Requests []item `json:"requests"`
	}{Requests: reqs}
	path := modelPath(model) + ":batchEmbedContents"
	if err := c.postJSON(ctx, path, body, &out); err != nil {
		return nil, err
	}
	if len(out.Embeddings) != len(texts) {
		return nil, fmt.Errorf("gemini: expected %d embeddings, got %d", len(texts), len(out.Embeddings))
	}

	vecs := make([][]float64, len(out.Embeddings))
	for i, e := range out.Embeddings {
		if len(e.Values) == 0 {
			return nil, fmt.Errorf("gemini: no embedding for text %d", i)
		}
		vecs[i] = e.Values
	}
	return vecs, nil
}
