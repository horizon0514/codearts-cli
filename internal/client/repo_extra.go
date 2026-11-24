package client

import (
	"context"
	"fmt"
	"net/url"
)

// RepoJSON performs a repository-scoped JSON request. Higher-level commands
// use this for small API wrappers while RawAPI remains the general escape hatch.
func (c *Client) RepoJSON(ctx context.Context, repositoryID int, method, path string, query url.Values, body interface{}) (interface{}, error) {
	if repositoryID <= 0 {
		return nil, fmt.Errorf("repository_id must be a positive integer")
	}
	var out interface{}
	if err := c.Do(ctx, method, c.RepoEndpoint(), path, query, body, &out); err != nil {
		return nil, err
	}
	return out, nil
}
