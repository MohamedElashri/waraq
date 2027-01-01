// Package freshrss implements the Google Reader operations used by Waraq.
package freshrss

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	api       = "/reader/api/0/"
	loginPath = "/accounts/ClientLogin"
)

var ErrUnavailable = errors.New("could not connect to FreshRSS")

var ErrAuth = errors.New("FreshRSS rejected the credentials or session")

// Endpoint accepts an installation URL or the API address shown in FreshRSS.
func Endpoint(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || strings.ContainsAny(raw, "?#") {
		return "", errors.New("enter a FreshRSS URL without credentials, query or fragment")
	}
	ip, _ := netip.ParseAddr(u.Hostname())
	loopback := ip.IsLoopback() || strings.EqualFold(u.Hostname(), "localhost")
	if u.Scheme != "https" && (u.Scheme != "http" || !loopback) {
		return "", errors.New("use HTTPS for FreshRSS outside localhost")
	}
	base := strings.TrimRight(u.String(), "/")
	if !strings.HasSuffix(base, "/greader.php") {
		base += "/api/greader.php"
	}
	return base, nil
}

type Client struct {
	endpoint    string
	transport   http.RoundTripper
	auth, token string
}

// Login keeps both session values in memory.
func Login(ctx context.Context, transport http.RoundTripper, endpoint, user, password string) (*Client, error) {
	endpoint, err := Endpoint(endpoint)
	if err != nil {
		return nil, err
	}
	if transport == nil {
		transport = http.DefaultTransport
	}
	c := &Client{endpoint: endpoint, transport: transport}
	body, err := c.request(ctx, loginPath, url.Values{"Email": {user}, "Passwd": {password}})
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(string(body), "\n") {
		if auth, ok := strings.CutPrefix(line, "Auth="); ok {
			c.auth = strings.TrimSpace(auth)
			break
		}
	}
	if c.auth == "" {
		return nil, ErrAuth
	}

	body, err = c.request(ctx, api+"token", nil)
	if err != nil {
		return nil, err
	}
	c.token = strings.TrimSpace(string(body))
	if c.token == "" {
		return nil, errors.New("FreshRSS returned an empty edit token")
	}
	return c, nil
}

type Subscription struct {
	ID, Title, Folder, IconURL, WebsiteURL, FeedURL string
}

func (c *Client) Subscriptions(ctx context.Context) ([]Subscription, error) {
	body, err := c.request(ctx, api+"subscription/list?output=json", nil)
	if err != nil {
		return nil, err
	}
	var data struct {
		Subscriptions []struct {
			ID, Title  string
			IconURL    any
			HTMLURL    any `json:"htmlUrl"`
			URL        any `json:"url"`
			Categories []struct{ Label string }
		}
	}
	if json.Unmarshal(body, &data) != nil || data.Subscriptions == nil {
		return nil, errors.New("invalid FreshRSS subscription list")
	}
	subs := make([]Subscription, 0, len(data.Subscriptions))
	for _, entry := range data.Subscriptions {
		if entry.ID == "" {
			return nil, errors.New("missing FreshRSS feed ID")
		}
		// Optional metadata must not prevent a subscription refresh.
		icon, _ := entry.IconURL.(string)
		website, _ := entry.HTMLURL.(string)
		feed, _ := entry.URL.(string)
		sub := Subscription{ID: entry.ID, Title: entry.Title, IconURL: c.iconURL(icon), WebsiteURL: website, FeedURL: feed}
		// FreshRSS assigns each feed to a single folder.
		if len(entry.Categories) > 0 {
			sub.Folder = entry.Categories[0].Label
		}
		subs = append(subs, sub)
	}
	return subs, nil
}

type Item struct {
	ID, Title, Author string
	FeedID, FeedTitle string
	HTML, URL         string
	Published         int64 // Unix seconds
	Categories        []string
	Enclosures        []Enclosure
}

type Enclosure struct{ Href, Type string }

type Page struct {
	Items        []Item
	Continuation string
}

func (c *Client) ReadingList(ctx context.Context, limit int, continuation string) (Page, error) {
	return c.ReadingListPage(ctx, limit, continuation, 0, false)
}

func (c *Client) ReadingListPage(ctx context.Context, limit int, continuation string, since int64, readOnly bool) (Page, error) {
	query := url.Values{"n": {strconv.Itoa(limit)}}
	if readOnly {
		query.Set("it", Read)
		query.Set("xt", Starred)
	}
	if since > 0 {
		query.Set("ot", strconv.FormatInt(since, 10))
	}
	if continuation != "" {
		query.Set("c", continuation)
	}
	body, err := c.request(ctx, api+"stream/contents/reading-list?"+query.Encode(), nil)
	if err != nil {
		return Page{}, err
	}
	return decodePage(body)
}

func decodePage(body []byte) (Page, error) {
	var data struct {
		Items []struct {
			ID, Title, Author    string
			Origin               struct{ StreamID, Title string }
			Summary, Content     struct{ Content string }
			Canonical, Alternate []struct{ Href string }
			Published            int64
			Categories           []string
			Enclosure            json.RawMessage
		}
		Continuation string
	}
	if json.Unmarshal(body, &data) != nil || data.Items == nil {
		return Page{}, errors.New("invalid FreshRSS article list")
	}
	page := Page{Items: make([]Item, 0, len(data.Items)), Continuation: data.Continuation}
	for _, entry := range data.Items {
		if entry.ID == "" {
			return Page{}, errors.New("missing FreshRSS article ID")
		}
		item := Item{
			ID: entry.ID, Title: entry.Title, Author: entry.Author, Published: entry.Published,
			FeedID: entry.Origin.StreamID, FeedTitle: entry.Origin.Title,
			HTML: entry.Summary.Content, Categories: entry.Categories,
		}
		if len(entry.Enclosure) > 0 {
			var enclosures []Enclosure
			if json.Unmarshal(entry.Enclosure, &enclosures) == nil {
				item.Enclosures = enclosures
			}
		}
		if item.HTML == "" {
			item.HTML = entry.Content.Content
		}
		if len(entry.Canonical) > 0 {
			item.URL = entry.Canonical[0].Href
		}
		if item.URL == "" && len(entry.Alternate) > 0 {
			item.URL = entry.Alternate[0].Href
		}
		page.Items = append(page.Items, item)
	}
	return page, nil
}

const (
	Read    = "user/-/state/com.google/read"
	Starred = "user/-/state/com.google/starred"
)

func (c *Client) SetFlag(ctx context.Context, id, flag string, enabled bool) error {
	if id == "" || (flag != Read && flag != Starred) {
		return errors.New("invalid FreshRSS item or flag")
	}
	action := "r"
	if enabled {
		action = "a"
	}
	body, err := c.request(ctx, api+"edit-tag", url.Values{"T": {c.token}, "i": {id}, action: {flag}})
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(body)) != "OK" {
		return errors.New("FreshRSS did not acknowledge edit")
	}
	return nil
}

func (c *Client) request(ctx context.Context, path string, form url.Values) ([]byte, error) {
	// Large history imports can span many requests. Bound each round trip.
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	method := http.MethodGet
	if form != nil {
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, c.endpoint+path, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, errors.New("invalid FreshRSS request")
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if c.auth != "" {
		req.Header.Set("Authorization", "GoogleLogin auth="+c.auth)
	}
	// A single round trip never forwards credentials on a redirect.
	resp, err := c.transport.RoundTrip(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ErrUnavailable
	}
	// A close failure must not invalidate an acknowledgement already read.
	defer func() {
		if err := resp.Body.Close(); err != nil {
			log.Print("Could not close FreshRSS response.")
		}
	}()
	// ClientLogin also returns 400 for an invalid username.
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden ||
		(path == loginPath && resp.StatusCode == http.StatusBadRequest) {
		return nil, ErrAuth
	}
	if resp.StatusCode >= 500 {
		return nil, fmt.Errorf("%w (HTTP %d)", ErrUnavailable, resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("FreshRSS returned HTTP %d", resp.StatusCode)
	}
	const maxBytes = 32 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, errors.New("could not read FreshRSS response")
	}
	if len(body) > maxBytes {
		return nil, errors.New("FreshRSS response exceeds 32 MiB")
	}
	return body, nil
}

// ChangeSubscription posts one mutation. FreshRSS assigns one folder per
// subscription. An empty label explicitly moves it to the default folder.
func (c *Client) ChangeSubscription(ctx context.Context, action string, sub Subscription) error {
	form := url.Values{"T": {c.token}, "ac": {action}, "s": {sub.ID}}
	if !strings.HasPrefix(sub.ID, "feed/") || sub.ID == "feed/" {
		return errors.New("invalid subscription")
	}
	switch action {
	case "subscribe", "edit":
		if sub.Title != "" {
			form.Set("t", sub.Title)
		}
		form.Set("a", "user/-/label/"+sub.Folder)
	case "unsubscribe":
	default:
		return errors.New("unknown subscription action")
	}
	body, err := c.request(ctx, api+"subscription/edit", form)
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(body)) != "OK" {
		return errors.New("FreshRSS did not acknowledge subscription change")
	}
	return nil
}
