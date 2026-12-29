package gemini

import (
	"context"
	"errors"
	"net/url"
)

// Model describes a Gemini model as reported by the API.
type Model struct {
	Name                       string   `json:"name"`
	BaseModelID                string   `json:"baseModelId,omitempty"`
	Version                    string   `json:"version,omitempty"`
	DisplayName                string   `json:"displayName,omitempty"`
	Description                string   `json:"description,omitempty"`
	InputTokenLimit            int      `json:"inputTokenLimit,omitempty"`
	OutputTokenLimit           int      `json:"outputTokenLimit,omitempty"`
	SupportedGenerationMethods []string `json:"supportedGenerationMethods,omitempty"`
}

// Models lists the models available to the account. It asks for the largest
// page the API serves and follows the continuation token until the list ends.
func (c *Client) Models(ctx context.Context) ([]Model, error) {
	var all []Model
	seen := map[string]bool{}
	path := "/models?pageSize=1000"
	for {
		var out struct {
			Models []Model `json:"models"`
			Next   string  `json:"nextPageToken"`
		}
		if err := c.getJSON(ctx, path, &out); err != nil {
			return nil, err
		}
		all = append(all, out.Models...)
		if out.Next == "" {
			return all, nil
		}
		// A token that comes back a second time would never let the list end.
		if seen[out.Next] {
			return nil, errors.New("gemini: the model list repeats a page token")
		}
		seen[out.Next] = true
		path = "/models?pageSize=1000&pageToken=" + url.QueryEscape(out.Next)
	}
}

// GetModel retrieves one model by name, with or without the "models/" prefix.
func (c *Client) GetModel(ctx context.Context, model string) (*Model, error) {
	var m Model
	path := modelPath(model)
	if err := c.getJSON(ctx, path, &m); err != nil {
		return nil, err
	}
	return &m, nil
}
