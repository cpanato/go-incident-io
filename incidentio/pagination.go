package incidentio

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"maps"
	"net/url"
)

// listAll iterates over the items stored under key in every page of path,
// following the pagination_meta.after cursor until the API stops returning one.
// An error is yielded once, with a zero item, and ends the iteration.
func listAll[T any](ctx context.Context, c *Client, path string, query url.Values, key string) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		// Clone so that ranging over the sequence again starts from the first page.
		q := maps.Clone(query)

		for {
			items, after, err := getPage[T](ctx, c, path, q, key)
			if err != nil {
				var zero T
				yield(zero, err)
				return
			}

			for _, item := range items {
				if !yield(item, nil) {
					return
				}
			}

			if after == "" {
				return
			}
			if after == q.Get("after") {
				var zero T
				yield(zero, fmt.Errorf("listing %s: pagination cursor %q did not advance", path, after))
				return
			}
			q.Set("after", after)
		}
	}
}

// getPage fetches a single page and returns its items and the cursor of the
// next page, which is empty on the last one.
func getPage[T any](ctx context.Context, c *Client, path string, query url.Values, key string) ([]T, string, error) {
	var envelope map[string]json.RawMessage
	if _, err := c.send(ctx, "GET", path, query, nil, &envelope); err != nil {
		return nil, "", err
	}

	var items []T
	if raw, ok := envelope[key]; ok {
		if err := json.Unmarshal(raw, &items); err != nil {
			return nil, "", err
		}
	}

	var meta struct {
		After string `json:"after"`
	}
	if raw, ok := envelope["pagination_meta"]; ok {
		if err := json.Unmarshal(raw, &meta); err != nil {
			return nil, "", err
		}
	}
	return items, meta.After, nil
}
