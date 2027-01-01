package freshrss

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"
	"unicode"
)

const (
	articleLabelPrefix = "user/-/label/"
	maxLabelNameBytes  = 191
)

var (
	ErrLabelFolderName = errors.New("FreshRSS already uses that name for a feed folder")
	ErrLabelNameLength = errors.New("FreshRSS label name is too long")
	freshRSSLabelName  = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;")
)

// ArticleLabels includes empty labels. The members of each label are keyed
// by the same article ID used by Items.
type ArticleLabels map[string]map[string]bool

// FreshRSS uses the same stream ID for both labels and folders and serves the
// folder first, so that stream cannot be used to resolve a shared name.
func (c *Client) labelCatalog(ctx context.Context) (labels, folders map[string]bool, err error) {
	body, err := c.request(ctx, api+"tag/list?output=json", nil)
	if err != nil {
		return nil, nil, err
	}
	var data struct {
		Tags []struct{ ID, Type string }
	}
	if json.Unmarshal(body, &data) != nil || data.Tags == nil {
		return nil, nil, errors.New("invalid FreshRSS label list")
	}
	folders, labels = map[string]bool{}, map[string]bool{}
	for _, entry := range data.Tags {
		name, ok := strings.CutPrefix(entry.ID, articleLabelPrefix)
		if !ok || name == "" {
			continue
		}
		switch entry.Type {
		case "folder":
			folders[name] = true
		case "tag":
			labels[name] = true
		}
	}
	return labels, folders, nil
}

func (c *Client) ArticleLabels(ctx context.Context, cachedIDs []string) (ArticleLabels, error) {
	catalog, folders, err := c.labelCatalog(ctx)
	if err != nil {
		return nil, err
	}
	result := make(ArticleLabels, len(catalog))
	var shared []string
	for name := range catalog {
		if folders[name] {
			result[name] = map[string]bool{}
			shared = append(shared, name)
			continue
		}
		ids, err := c.streamIDs(ctx, url.Values{"s": {articleLabelPrefix + name}})
		if err != nil {
			return nil, err
		}
		result[name] = ids
	}
	if len(shared) == 0 {
		return result, nil
	}
	for batch := range slices.Chunk(cachedIDs, itemBatchSize) {
		items, err := c.Items(ctx, batch)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			for _, name := range shared {
				if itemHasLabel(item, name, true) {
					result[name][item.ID] = true
				}
			}
		}
	}
	return result, nil
}

func itemHasLabel(item Item, name string, sharedWithFolder bool) bool {
	categories := item.Categories
	if sharedWithFolder {
		// In Google Reader format FreshRSS emits the feed folder before
		// article labels, even if both entries have the same value.
		folder := slices.IndexFunc(categories, func(value string) bool {
			return strings.HasPrefix(value, articleLabelPrefix)
		})
		if folder >= 0 {
			categories = categories[folder+1:]
		}
	}
	return slices.Contains(categories, articleLabelPrefix+name)
}

// SetArticleLabel applies an idempotent change. A successful response for
// edit-tag is insufficient on its own: FreshRSS can acknowledge missing
// articles, so confirm every requested article against a separate read.
func (c *Client) SetArticleLabel(ctx context.Context, ids []string, name string, apply, create bool) error {
	if strings.TrimSpace(name) == "" || len(ids) == 0 {
		return errors.New("invalid FreshRSS article label or selection")
	}
	remaining := make(map[string]bool, len(ids))
	for _, id := range ids {
		if id == "" || remaining[id] {
			return errors.New("invalid FreshRSS article selection")
		}
		remaining[id] = true
	}
	catalog, folders, err := c.labelCatalog(ctx)
	if err != nil {
		return err
	}
	exists := catalog[name]
	if !exists && !create {
		return errors.New("FreshRSS article label no longer exists")
	}
	if !exists && folders[name] {
		return ErrLabelFolderName
	}
	if !exists {
		// FreshRSS truncates new label names after HTML escaping.
		if len(freshRSSLabelName.Replace(name)) > maxLabelNameBytes {
			return ErrLabelNameLength
		}
		if strings.ContainsFunc(name, unicode.IsControl) {
			return errors.New("invalid FreshRSS article label")
		}
	}
	action := "r"
	if apply {
		action = "a"
	}
	for batch := range slices.Chunk(ids, itemBatchSize) {
		body, err := c.request(ctx, api+"edit-tag", url.Values{"T": {c.token}, "i": batch, action: {articleLabelPrefix + name}})
		if err != nil {
			return err
		}
		if strings.TrimSpace(string(body)) != "OK" {
			return errors.New("FreshRSS did not acknowledge the label change")
		}
	}
	if !exists {
		catalog, folders, err = c.labelCatalog(ctx)
		if err != nil {
			return err
		}
		if !catalog[name] {
			return errors.New("FreshRSS did not confirm the new label")
		}
	}
	confirmed := 0
	for batch := range slices.Chunk(ids, itemBatchSize) {
		items, err := c.Items(ctx, batch)
		if err != nil {
			return err
		}
		for _, item := range items {
			if !remaining[item.ID] {
				return errors.New("invalid FreshRSS label readback")
			}
			delete(remaining, item.ID)
			if itemHasLabel(item, name, folders[name]) == apply {
				confirmed++
			}
		}
	}
	if confirmed != len(ids) {
		return errors.New("FreshRSS did not confirm the label change for all selected articles")
	}
	return nil
}
