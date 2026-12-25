// Package api is a client for the ContextY'all /v1 HTTP API.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Client calls one ContextY'all server with one API key.
type Client struct {
	Host      string // e.g. https://contextyall.dev, no trailing slash
	Project   string // project key, e.g. my-app; not needed for Whoami or Health
	Key       string // raw API key (cyall_...)
	UserAgent string
	HTTP      *http.Client
	// Trace, when set, is called with one line per request and response.
	// The Authorization header is never passed to it.
	Trace func(format string, args ...any)
}

// Meta is an entry's metadata, as returned by PUT, ?meta=1 and list.
type Meta struct {
	Key         string    `json:"key"`
	ContentType string    `json:"contentType"`
	Version     int       `json:"version"`
	ETag        string    `json:"etag"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
	Size        *int64    `json:"size,omitempty"` // list only
}

// Entry is an entry's body with its metadata.
type Entry struct {
	Meta
	Body []byte
	// Raw is the server's ?meta=1 JSON envelope, unchanged.
	Raw json.RawMessage
}

// Whoami describes the key making the request.
type Whoami struct {
	ID      string   `json:"id,omitempty"` // the key's public id (server 1.1.0 and later)
	Project string   `json:"project"`
	Kind    string   `json:"kind"`
	Scopes  []string `json:"scopes"`
	Label   string   `json:"label"`
}

// Error is a non-2xx answer from the server.
type Error struct {
	Status         int
	Code           string // the body's "error" field, e.g. precondition_failed
	Required       string // insufficient_scope only
	CurrentVersion *int   // precondition_failed only
	ETag           string // current ETag, when the server sent one
	Location       string // a redirect's target, when the server sent one
}

func (e *Error) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("HTTP %d [%s]", e.Status, e.Code)
	}
	return fmt.Sprintf("HTTP %d", e.Status)
}

// EntryPath percent-encodes each segment of an entry key, keeping the slashes.
func EntryPath(key string) string {
	parts := strings.Split(key, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

func (c *Client) projectURL(rest string) string {
	return c.Host + "/v1/projects/" + url.PathEscape(c.Project) + rest
}

func (c *Client) do(ctx context.Context, method, u string, body []byte, hdr http.Header) (*http.Response, []byte, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return nil, nil, err
	}
	for k, v := range hdr {
		req.Header[k] = v
	}
	if c.Key != "" {
		req.Header.Set("Authorization", "Bearer "+c.Key)
	}
	if c.UserAgent != "" {
		req.Header.Set("User-Agent", c.UserAgent)
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{CheckRedirect: NoRedirects}
	}
	start := time.Now()
	if c.Trace != nil {
		c.Trace("> %s %s", method, u)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if c.Trace != nil {
		c.Trace("< %d %s (%d bytes, %s)", resp.StatusCode, resp.Header.Get("Content-Type"), len(data), time.Since(start).Round(time.Millisecond))
	}
	if err != nil {
		return nil, nil, err
	}
	if resp.StatusCode >= 300 && resp.StatusCode != http.StatusNotModified {
		return resp, data, parseError(resp, data)
	}
	return resp, data, nil
}

// NoRedirects is an http.Client CheckRedirect that never follows one. Go
// re-sends a redirected PUT or DELETE as a GET, whose 200 would look like
// success; a redirect is reported as an Error with its Location instead.
func NoRedirects(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

func parseError(resp *http.Response, data []byte) *Error {
	e := &Error{Status: resp.StatusCode, ETag: resp.Header.Get("ETag"), Location: resp.Header.Get("Location")}
	var b struct {
		Error          string `json:"error"`
		Required       string `json:"required"`
		CurrentVersion *int   `json:"currentVersion"`
	}
	if json.Unmarshal(data, &b) == nil {
		e.Code, e.Required, e.CurrentVersion = b.Error, b.Required, b.CurrentVersion
	}
	return e
}

// Whoami calls GET /v1/whoami.
func (c *Client) Whoami(ctx context.Context) (*Whoami, error) {
	_, data, err := c.do(ctx, http.MethodGet, c.Host+"/v1/whoami", nil, nil)
	if err != nil {
		return nil, err
	}
	var w Whoami
	if err := json.Unmarshal(data, &w); err != nil {
		return nil, fmt.Errorf("unexpected /v1/whoami response: %w", err)
	}
	return &w, nil
}

// Health calls GET /health. It returns the decoded body even on 503.
func (c *Client) Health(ctx context.Context) (map[string]any, int, error) {
	resp, data, err := c.do(ctx, http.MethodGet, c.Host+"/health", nil, nil)
	if resp == nil {
		return nil, 0, err
	}
	var m map[string]any
	_ = json.Unmarshal(data, &m)
	return m, resp.StatusCode, nil
}

// Get reads one entry with its metadata (GET ?meta=1). The body is the
// stored text, byte for byte, even for JSON entries.
func (c *Client) Get(ctx context.Context, key string) (*Entry, error) {
	_, data, err := c.do(ctx, http.MethodGet, c.projectURL("/entries/"+EntryPath(key))+"?meta=1", nil, nil)
	if err != nil {
		return nil, err
	}
	var env struct {
		Meta
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, fmt.Errorf("unexpected response for %s: %w", key, err)
	}
	e := &Entry{Meta: env.Meta, Raw: json.RawMessage(data)}
	if isJSONType(env.ContentType) {
		// The server splices the stored JSON text in as-is, as the last
		// member. Decoding drops whitespace around a value, so cut the
		// stored text out of the envelope instead.
		e.Body = splicedValue(data, env.Value)
	} else {
		var s string
		if err := json.Unmarshal(env.Value, &s); err != nil {
			return nil, fmt.Errorf("unexpected value for %s: %w", key, err)
		}
		e.Body = []byte(s)
	}
	return e, nil
}

// splicedValue returns the text of the envelope's last member, "value",
// exactly as the server sent it, whitespace included. It falls back to
// value (the decoded bytes) when the envelope isn't shaped that way.
func splicedValue(data []byte, value json.RawMessage) []byte {
	dec := json.NewDecoder(bytes.NewReader(data))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return value
	}
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return value
		}
		if k, _ := t.(string); k == "value" {
			rest := bytes.TrimLeft(data[dec.InputOffset():], " \t\r\n")
			end := bytes.LastIndexByte(data, '}')
			start := len(data) - len(rest)
			if len(rest) == 0 || rest[0] != ':' || end < start+1 {
				return value
			}
			raw := data[start+1 : end]
			if !bytes.Equal(bytes.TrimSpace(raw), value) {
				return value
			}
			return raw
		}
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return value
		}
	}
	return value
}

// PutOptions are the preconditions for Put.
type PutOptions struct {
	IfMatch string // send If-Match with this ETag
	Create  bool   // send If-None-Match: *
}

// Put creates or replaces an entry. created is true on 201.
func (c *Client) Put(ctx context.Context, key string, body []byte, contentType string, o PutOptions) (meta *Meta, created bool, err error) {
	h := http.Header{}
	h.Set("Content-Type", contentType)
	if o.IfMatch != "" {
		h.Set("If-Match", o.IfMatch)
	}
	if o.Create {
		h.Set("If-None-Match", "*")
	}
	if body == nil {
		body = []byte{}
	}
	resp, data, err := c.do(ctx, http.MethodPut, c.projectURL("/entries/"+EntryPath(key)), body, h)
	if err != nil {
		return nil, false, err
	}
	var m Meta
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, false, fmt.Errorf("unexpected response for %s: %w", key, err)
	}
	return &m, resp.StatusCode == http.StatusCreated, nil
}

// Upsert is one item to add to a JSON array entry, or to merge into the item
// with the same value in the Match field.
type Upsert struct {
	Match       string          `json:"match"`
	Set         json.RawMessage `json:"set"`                   // a JSON object holding Match
	SetOnInsert json.RawMessage `json:"setOnInsert,omitempty"` // fields for a new item only
}

// UpsertResult is the entry's metadata after an upsert.
type UpsertResult struct {
	Meta
	Inserted bool `json:"inserted"` // the item was new
}

// Upsert applies u to the entry, guarded by ifMatch when it isn't empty.
// created is true when the entry itself was new.
func (c *Client) Upsert(ctx context.Context, key string, u Upsert, ifMatch string) (res *UpsertResult, created bool, err error) {
	// json.Marshal would send each <, > and & as six bytes, and the server's
	// size limit applies to the request too.
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(map[string]Upsert{"upsert": u}); err != nil {
		return nil, false, err
	}
	body := bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
	h := http.Header{}
	h.Set("Content-Type", "application/json")
	if ifMatch != "" {
		h.Set("If-Match", ifMatch)
	}
	resp, data, err := c.do(ctx, http.MethodPatch, c.projectURL("/entries/"+EntryPath(key)), body, h)
	if err != nil {
		return nil, false, err
	}
	var r UpsertResult
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, false, fmt.Errorf("unexpected response for %s: %w", key, err)
	}
	return &r, resp.StatusCode == http.StatusCreated, nil
}

// Delete deletes an entry, guarded by ifMatch when it isn't empty.
func (c *Client) Delete(ctx context.Context, key, ifMatch string) error {
	h := http.Header{}
	if ifMatch != "" {
		h.Set("If-Match", ifMatch)
	}
	_, _, err := c.do(ctx, http.MethodDelete, c.projectURL("/entries/"+EntryPath(key)), nil, h)
	return err
}

// ListPage is one page of GET /entries.
type ListPage struct {
	Entries []Meta  `json:"entries"`
	Next    *string `json:"next"`
}

// List fetches one page of entries under prefix, after the given key.
func (c *Client) List(ctx context.Context, prefix, after string, limit int) (*ListPage, error) {
	q := url.Values{}
	if prefix != "" {
		q.Set("prefix", prefix)
	}
	if after != "" {
		q.Set("after", after)
	}
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	u := c.projectURL("/entries")
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	_, data, err := c.do(ctx, http.MethodGet, u, nil, nil)
	if err != nil {
		return nil, err
	}
	var p ListPage
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("unexpected list response: %w", err)
	}
	return &p, nil
}

// ListAll follows pages until the end, or until max entries (max <= 0: no cap).
// newCtx gives each page request its own context, so a per-request timeout
// applies to each page rather than to the whole listing.
func (c *Client) ListAll(newCtx func() (context.Context, context.CancelFunc), prefix string, max int) ([]Meta, error) {
	var out []Meta
	after := ""
	for {
		limit := 1000
		if max > 0 && max-len(out) < limit {
			limit = max - len(out)
		}
		ctx, cancel := newCtx()
		p, err := c.List(ctx, prefix, after, limit)
		cancel()
		if err != nil {
			return nil, err
		}
		out = append(out, p.Entries...)
		if p.Next == nil || (max > 0 && len(out) >= max) {
			return out, nil
		}
		after = *p.Next
	}
}

func isJSONType(t string) bool {
	return t == "application/json" || strings.HasSuffix(t, "+json")
}

// IsJSONType reports whether a media type holds JSON, as the server decides it.
func IsJSONType(t string) bool { return isJSONType(t) }
