package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpsert(t *testing.T) {
	h := newHarness(t)
	h.login(rwKey)
	value := func() string {
		v, _, _ := h.srv.Value("my-app", "people")
		return v
	}

	r := h.run("upsert", "people", "--match", "email", "--value", `{"email":"a@example.com","n":12345678901234567890}`, "--on-insert", `{"added":1}`)
	if r.code != 0 || r.out != "" || !strings.Contains(r.errOut, "Created people with 1 item (v1)") {
		t.Fatalf("create: %+v", r)
	}
	h.stdin = `{"email":"b@example.com"}`
	if r = h.run("upsert", "people", "-m", "email"); r.code != 0 || !strings.Contains(r.errOut, "Added an item to people (v1 → v2)") {
		t.Fatalf("add from stdin: %+v", r)
	}
	file := filepath.Join(t.TempDir(), "a.json")
	if err := os.WriteFile(file, []byte(`{"email":"a@example.com","name":"<A>"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if r = h.run("upsert", "people", file, "--match", "email", "--on-insert", `{"added":2}`); r.code != 0 || !strings.Contains(r.errOut, "Updated an item in people (v2 → v3)") {
		t.Fatalf("update from a file: %+v", r)
	}
	var items []map[string]any
	if err := json.Unmarshal([]byte(value()), &items); err != nil || len(items) != 2 || items[0]["name"] != "<A>" || items[0]["added"] != 1.0 {
		t.Fatalf("stored %s (%v)", value(), err)
	}
	if !strings.Contains(value(), "12345678901234567890") {
		t.Errorf("a big number was changed: %s", value())
	}

	r = h.run("upsert", "people", file, "--match", "email", "--json")
	var out struct {
		Key      string
		Version  int
		Inserted *bool
	}
	if err := json.Unmarshal([]byte(r.out), &out); err != nil || out.Key != "people" || out.Version != 4 || out.Inserted == nil || *out.Inserted {
		t.Errorf("--json: %+v (%v)", r, err)
	}
}

func TestUpsertErrors(t *testing.T) {
	h := newHarness(t)
	h.login(rwKey)
	h.srv.Seed("my-app", "text", "text/plain", "[]")
	h.srv.Seed("my-app", "object", "application/json", `{"id":1}`)
	h.srv.Seed("my-app", "list", "application/json", `[]`)
	item := `{"id":1}`
	for _, c := range []struct {
		args []string
		code int
		msg  string
	}{
		{[]string{"upsert", "list", "--value", item}, ExitUsage, "missing --match"},
		{[]string{"upsert", "--match", "id"}, ExitUsage, "missing entry key"},
		{[]string{"upsert", "list", "f.json", "--match", "id", "--value", item}, ExitUsage, "not both"},
		{[]string{"upsert", "list", "no-such-file.json", "--match", "id"}, ExitUsage, "no-such-file.json"},
		{[]string{"upsert", "list", "--match", "id"}, ExitUsage, "stdin isn't valid JSON"},
		{[]string{"upsert", "list", "--match", "id", "--value", "{nope"}, ExitUsage, "--value isn't valid JSON"},
		{[]string{"upsert", "list", "--match", "id", "--value", "[1]"}, ExitUsage, "must be a JSON object"},
		{[]string{"upsert", "list", "--match", "id", "--value", "null"}, ExitUsage, "must be a JSON object"},
		{[]string{"upsert", "list", "--match", "email", "--value", item}, ExitUsage, `no "email" field`},
		{[]string{"upsert", "list", "--match", "id", "--value", item, "--on-insert", "1"}, ExitUsage, "--on-insert must be a JSON object"},
		{[]string{"upsert", "list", "--match", "id", "--value", `{"id":""}`}, ExitUsage, "non-empty string or a whole number"},
		{[]string{"upsert", "text", "--match", "id", "--value", item}, ExitFailure, "isn't a JSON array"},
		{[]string{"upsert", "object", "--match", "id", "--value", item}, ExitFailure, "isn't a JSON array"},
		{[]string{"upsert", "list", "--match", "id", "--value", item, "--if-match", `"1-v1"`}, ExitConflict, "changed by someone else"},
	} {
		if r := h.run(c.args...); r.code != c.code || !strings.Contains(r.errOut, c.msg) {
			t.Errorf("%v: %+v, want code %d and %q", c.args, r, c.code, c.msg)
		}
	}
	if v, version, _ := h.srv.Value("my-app", "list"); v != "[]" || version != 1 {
		t.Errorf("a refused upsert changed the entry: %s v%d", v, version)
	}

	h.srv.MaxBytes = 60
	if r := h.run("upsert", "list", "--match", "id", "--value", `{"id":1,"note":"`+strings.Repeat("x", 100)+`"}`); r.code != ExitTooLarge || !strings.Contains(r.errOut, "would be larger") {
		t.Errorf("too large: %+v", r)
	}
	h.srv.NoUpsert = true
	if r := h.run("upsert", "list", "--match", "id", "--value", item); r.code != ExitNotFound || !strings.Contains(r.errOut, "too old for upserts") {
		t.Errorf("old server: %+v", r)
	}

	h.tty = true
	if r := h.run("upsert", "list", "--match", "id"); r.code != ExitUsage || !strings.Contains(r.errOut, "no item") {
		t.Errorf("terminal without an item: %+v", r)
	}
}

// An empty --if-match, such as an unset variable in a script, must not turn a
// guarded write or delete into an unguarded one.
func TestEmptyIfMatchIsRefused(t *testing.T) {
	h := newHarness(t)
	h.login(rwKey)
	h.srv.Seed("my-app", "list", "application/json", `[]`)
	for _, args := range [][]string{
		{"put", "list", "--value", "x"},
		{"put", "new", "--create", "--value", "x"},
		{"rm", "-y", "list"},
		{"upsert", "list", "--match", "id", "--value", `{"id":1}`},
	} {
		for _, etag := range []string{"", " "} {
			r := h.run(append(args, "--if-match", etag)...)
			if r.code != ExitUsage || !strings.Contains(r.errOut, "--if-match is empty") {
				t.Errorf("%v with %q: %+v", args, etag, r)
			}
		}
	}
	if v, version, ok := h.srv.Value("my-app", "list"); !ok || v != "[]" || version != 1 {
		t.Errorf("the entry changed: %q v%d", v, version)
	}
	if _, _, ok := h.srv.Value("my-app", "new"); ok {
		t.Error("put created an entry")
	}
}
