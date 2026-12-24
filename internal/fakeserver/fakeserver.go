// Package fakeserver is an in-memory stand-in for the ContextY'all /v1 API,
// for tests. It follows the real server's status codes, error codes, ETags
// and pagination, but not its storage or limits beyond MaxBytes.
package fakeserver

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Key is an API key the fake accepts.
type Key struct {
	ID      string
	Project string
	Kind    string
	Scopes  []string
	Label   string
}

type entry struct {
	id          int
	key, ctype  string
	value       string
	version     int
	created, up time.Time
}

// Server is the fake. Create one with New.
type Server struct {
	*httptest.Server
	mu       sync.Mutex
	keys     map[string]Key
	entries  map[string]map[string]*entry // project -> key -> entry
	nextID   int
	NoWhoami bool // behave like a server from before /v1/whoami
	MaxBytes int
	// BeforePut, when set, runs before each PUT is applied (to simulate a
	// concurrent writer).
	BeforePut func()
	// Signups are the people who joined the waitlist, by email.
	Signups map[string]Signup
	// WaitlistError, when set, is the error code every signup gets.
	WaitlistError string
}

// New starts a fake server with the given keys.
func New(keys map[string]Key) *Server {
	s := &Server{keys: keys, entries: map[string]map[string]*entry{}, nextID: 100, MaxBytes: 1 << 20}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	return s
}

// Seed stores an entry directly.
func (s *Server) Seed(project, key, ctype, value string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.store(project, key, ctype, value)
}

// Value returns an entry's stored value and version.
func (s *Server) Value(project, key string) (string, int, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.entries[project][key]
	if !ok {
		return "", 0, false
	}
	return e.value, e.version, true
}

func (s *Server) store(project, key, ctype, value string) *entry {
	if s.entries[project] == nil {
		s.entries[project] = map[string]*entry{}
	}
	now := time.Now().UTC().Truncate(time.Second)
	e, ok := s.entries[project][key]
	if !ok {
		s.nextID++
		e = &entry{id: s.nextID, key: key, created: now}
		s.entries[project][key] = e
	}
	e.ctype, e.value, e.up = ctype, value, now
	e.version++
	return e
}

func etag(e *entry) string { return fmt.Sprintf(`"%d-v%d"`, e.id, e.version) }

func meta(e *entry) map[string]any {
	return map[string]any{"key": e.key, "contentType": e.ctype, "version": e.version, "etag": etag(e), "createdAt": e.created, "updatedAt": e.up}
}

func isJSON(t string) bool { return t == "application/json" || strings.HasSuffix(t, "+json") }

var (
	projectPath = regexp.MustCompile(`^/v1/projects/([^/]+)/entries(?:/(.+))?$`)
	tagRe       = regexp.MustCompile(`^\s*(?:W/)?"(\d+)-v(\d+)"\s*$`)
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func errJSON(w http.ResponseWriter, status int, code string, extra ...any) {
	m := map[string]any{"error": code}
	for i := 0; i+1 < len(extra); i += 2 {
		m[extra[i].(string)] = extra[i+1]
	}
	writeJSON(w, status, m)
}

func (s *Server) auth(w http.ResponseWriter, r *http.Request) (Key, bool) {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		w.Header().Set("WWW-Authenticate", "Bearer")
		errJSON(w, 401, "missing_token")
		return Key{}, false
	}
	k, ok := s.keys[strings.TrimPrefix(h, "Bearer ")]
	if !ok {
		errJSON(w, 401, "invalid_token")
		return Key{}, false
	}
	return k, true
}

func has(scopes []string, s string) bool {
	for _, x := range scopes {
		if x == s {
			return true
		}
	}
	return false
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.URL.Path == "/health" {
		writeJSON(w, 200, map[string]string{"status": "ok", "db": "ok"})
		return
	}
	if r.URL.Path == "/v1/whoami" && r.Method == http.MethodGet && !s.NoWhoami {
		k, ok := s.auth(w, r)
		if !ok {
			return
		}
		writeJSON(w, 200, map[string]any{"id": k.ID, "project": k.Project, "kind": k.Kind, "scopes": k.Scopes, "label": k.Label})
		return
	}
	if r.URL.Path == "/v1/waitlist" && r.Method == http.MethodPost {
		s.waitlist(w, r)
		return
	}
	m := projectPath.FindStringSubmatch(r.URL.EscapedPath())
	if m == nil {
		errJSON(w, 404, "not_found")
		return
	}
	k, ok := s.auth(w, r)
	if !ok {
		return
	}
	project := m[1]
	if k.Project != project {
		errJSON(w, 404, "not_found")
		return
	}
	need := "entries:read"
	if r.Method == http.MethodPut || r.Method == http.MethodDelete {
		need = "entries:write"
	}
	if !has(k.Scopes, need) {
		errJSON(w, 403, "insufficient_scope", "required", need)
		return
	}
	entries := s.entries[project]
	if m[2] == "" {
		if r.Method != http.MethodGet {
			errJSON(w, 404, "not_found")
			return
		}
		s.list(w, r, entries)
		return
	}
	segs := strings.Split(m[2], "/")
	for i, seg := range segs {
		u, err := urlUnescape(seg)
		if err != nil || u == "" {
			errJSON(w, 400, "invalid_key")
			return
		}
		segs[i] = u
	}
	key := strings.Join(segs, "/")
	e := entries[key]
	switch r.Method {
	case http.MethodGet:
		if e == nil {
			errJSON(w, 404, "not_found")
			return
		}
		w.Header().Set("ETag", etag(e))
		if q := r.URL.Query().Get("meta"); q == "1" || q == "true" {
			mm := meta(e)
			if isJSON(e.ctype) {
				// As the server does: the stored JSON text is spliced in
				// unchanged (json.RawMessage would be compacted), last.
				head, _ := json.Marshal(mm)
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(200)
				_, _ = io.WriteString(w, string(head[:len(head)-1])+`,"value":`+e.value+"}")
				return
			}
			mm["value"] = e.value
			writeJSON(w, 200, mm)
			return
		}
		w.Header().Set("Content-Type", e.ctype)
		_, _ = io.WriteString(w, e.value)
	case http.MethodPut:
		body, _ := io.ReadAll(r.Body)
		if len(body) > s.MaxBytes {
			errJSON(w, 413, "entry_too_large")
			return
		}
		ct := strings.TrimSpace(strings.SplitN(r.Header.Get("Content-Type"), ";", 2)[0])
		if ct == "" {
			ct = "text/plain"
		}
		if isJSON(ct) && !json.Valid(body) {
			errJSON(w, 400, "invalid_json")
			return
		}
		if s.BeforePut != nil {
			f := s.BeforePut
			s.BeforePut = nil
			s.mu.Unlock()
			f()
			s.mu.Lock()
			e = s.entries[project][key]
		}
		if r.Header.Get("If-None-Match") == "*" && e != nil {
			w.Header().Set("ETag", etag(e))
			errJSON(w, 412, "precondition_failed", "currentVersion", e.version)
			return
		}
		if im := r.Header.Get("If-Match"); im != "" {
			t := tagRe.FindStringSubmatch(im)
			if t == nil {
				errJSON(w, 400, "invalid_if_match")
				return
			}
			if e == nil || strconv.Itoa(e.id) != t[1] || strconv.Itoa(e.version) != t[2] {
				var cv any
				if e != nil {
					w.Header().Set("ETag", etag(e))
					cv = e.version
				}
				errJSON(w, 412, "precondition_failed", "currentVersion", cv)
				return
			}
		}
		created := e == nil
		e = s.store(project, key, ct, string(body))
		w.Header().Set("ETag", etag(e))
		status := 200
		if created {
			status = 201
		}
		writeJSON(w, status, meta(e))
	case http.MethodDelete:
		if e == nil {
			errJSON(w, 404, "not_found")
			return
		}
		if im := r.Header.Get("If-Match"); im != "" {
			t := tagRe.FindStringSubmatch(im)
			if t == nil {
				errJSON(w, 400, "invalid_if_match")
				return
			}
			if strconv.Itoa(e.id) != t[1] || strconv.Itoa(e.version) != t[2] {
				errJSON(w, 412, "precondition_failed", "currentVersion", e.version)
				return
			}
		}
		delete(entries, key)
		w.WriteHeader(204)
	default:
		errJSON(w, 404, "not_found")
	}
}

func (s *Server) list(w http.ResponseWriter, r *http.Request, entries map[string]*entry) {
	q := r.URL.Query()
	prefix, after := q.Get("prefix"), q.Get("after")
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}
	var keys []string
	for k := range entries {
		if strings.HasPrefix(k, prefix) && k > after {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var next any
	if len(keys) > limit {
		keys = keys[:limit]
		next = keys[len(keys)-1]
	}
	out := []map[string]any{}
	for _, k := range keys {
		mm := meta(entries[k])
		mm["size"] = len(entries[k].value)
		out = append(out, mm)
	}
	writeJSON(w, 200, map[string]any{"entries": out, "next": next})
}

func urlUnescape(s string) (string, error) {
	return pathUnescape(s)
}
