package freshrss

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
)

const (
	idPageSize    = 1000
	itemBatchSize = 100
)

// FlagIDs returns candidates for reconciliation. Even a server that omits its
// continuation may have capped the response, so confirm removals with Items.
func (c *Client) FlagIDs(ctx context.Context) (unread, starred map[string]bool, err error) {
	unread, err = c.streamIDs(ctx, url.Values{"s": {"user/-/state/com.google/reading-list"}, "xt": {Read}})
	if err != nil {
		return nil, nil, err
	}
	starred, err = c.streamIDs(ctx, url.Values{"s": {Starred}})
	if err != nil {
		return nil, nil, err
	}
	return unread, starred, nil
}

func (c *Client) streamIDs(ctx context.Context, query url.Values) (map[string]bool, error) {
	query.Set("n", strconv.Itoa(idPageSize))
	ids := make(map[string]bool)
	seen := make(map[string]bool)
	for {
		body, err := c.request(ctx, api+"stream/items/ids?"+query.Encode(), nil)
		if err != nil {
			return nil, err
		}
		var page struct {
			ItemRefs     []struct{ ID string }
			Continuation string
		}
		if json.Unmarshal(body, &page) != nil || page.ItemRefs == nil {
			return nil, errors.New("invalid FreshRSS ID list")
		}
		for _, ref := range page.ItemRefs {
			// FreshRSS lists decimal IDs here but returns hexadecimal IDs in article data.
			n, err := strconv.ParseUint(ref.ID, 10, 64)
			if err != nil || n == 0 {
				return nil, errors.New("invalid FreshRSS article ID")
			}
			ids[fmt.Sprintf("tag:google.com,2005:reader/item/%016x", n)] = true
		}
		next := page.Continuation
		if next == "" {
			if len(page.ItemRefs) >= idPageSize {
				return nil, errors.New("FreshRSS ID list missing continuation")
			}
			return ids, nil
		}
		if seen[next] || len(page.ItemRefs) == 0 {
			return nil, errors.New("invalid FreshRSS ID continuation")
		}
		seen[next] = true
		query.Set("c", next)
	}
}

// Items fetches authoritative article flags in batches. FreshRSS can omit
// articles that have since been removed. Omitted items supply no flag updates.
func (c *Client) Items(ctx context.Context, ids []string) ([]Item, error) {
	var items []Item
	for batch := range slices.Chunk(ids, itemBatchSize) {
		body, err := c.request(ctx, api+"stream/items/contents", url.Values{"i": batch})
		if err != nil {
			return nil, err
		}
		page, err := decodePage(body)
		if err != nil {
			return nil, err
		}
		if page.Continuation != "" {
			return nil, errors.New("incomplete FreshRSS article batch")
		}
		for _, item := range page.Items {
			if item.Categories == nil || !slices.Contains(batch, item.ID) {
				return nil, errors.New("invalid FreshRSS article batch")
			}
			items = append(items, item)
		}
	}
	return items, nil
}
