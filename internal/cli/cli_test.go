package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DrewAPicture/cyall-cli/internal/config"
	"github.com/DrewAPicture/cyall-cli/internal/fakeserver"
	"github.com/zalando/go-keyring"
)

const (
	rwKey    = "cyall_Ab12Cd34Ef56Gh78_123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghij" // current format
	roKey    = "cyall_BBBBBBBBBBBBBBBB_BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
	otherKey = "cyall_CCCCCCCCCCCCCCCC_CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC"
)

type harness struct {
	t      *testing.T
	srv    *fakeserver.Server
	cwd    string
	tty    bool
	stdin  string
	in     io.Reader    // if set, used as stdin instead of stdin
	http   *http.Client // if set, used instead of the fake server's client
	editor func(path string) error
	// secrets are the answers to hidden prompts, in order; then rwKey.
	secrets []string
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	keyring.MockInit()
	t.Setenv("CYALL_CONFIG_DIR", t.TempDir())
	for _, v := range []string{"CYALL_PROFILE", "CYALL_HOST", "CYALL_PROJECT", "CYALL_KEY", "XDG_CONFIG_HOME"} {
		t.Setenv(v, "")
	}
	srv := fakeserver.New(map[string]fakeserver.Key{
		rwKey:    {ID: "Ab12Cd34Ef56Gh78", Project: "my-app", Kind: "agent", Scopes: []string{"entries:read", "entries:write"}, Label: "test agent"},
		roKey:    {Project: "my-app", Kind: "consumer", Scopes: []string{"entries:read"}},
		otherKey: {Project: "other", Kind: "agent", Scopes: []string{"entries:read", "entries:write"}},
	})
	t.Cleanup(srv.Close)
	return &harness{t: t, srv: srv, cwd: t.TempDir()}
}

type result struct {
	code        int
	out, errOut string
}

func (h *harness) run(args ...string) result {
	h.t.Helper()
	var out, errOut bytes.Buffer
	var in io.Reader = strings.NewReader(h.stdin)
	if h.in != nil {
		in = h.in
	}
	client := h.srv.Client()
	if h.http != nil {
		client = h.http
	}
	a := &App{
		In:        in,
		Out:       &out,
		Err:       &errOut,
		StdinTTY:  h.tty,
		StdoutTTY: h.tty,
		Getwd:     func() (string, error) { return h.cwd, nil },
		HTTP:      client,
		RunEditor: h.editor,
		ReadSecret: func() (string, error) {
			if len(h.secrets) > 0 {
				k := h.secrets[0]
				h.secrets = h.secrets[1:]
				return k, nil
			}
			return rwKey, nil
		},
	}
	code := Execute(a, args)
	h.stdin = ""
	h.in = nil
	return result{code, out.String(), errOut.String()}
}

func (h *harness) login(key string, extra ...string) {
	h.t.Helper()
	h.stdin = key
	r := h.run(append([]string{"login", "--key-stdin", "--host", h.srv.URL}, extra...)...)
	if r.code != 0 {
		h.t.Fatalf("login failed: %d %s", r.code, r.errOut)
	}
}

func TestHelpForms(t *testing.T) {
	h := newHarness(t)
	for _, args := range [][]string{
		{"help", "put"}, {"put", "-h"}, {"put", "--help"},
	} {
		r := h.run(args...)
		if r.code != 0 || !strings.Contains(r.out, "cyall put <key> [file]") {
			t.Errorf("%v: code %d, out %q", args, r.code, r.out)
		}
	}
	for _, args := range [][]string{
		{"help", "profile", "ls"}, {"profile", "ls", "-h"}, {"profile", "help", "ls"},
	} {
		r := h.run(args...)
		if r.code != 0 || !strings.Contains(r.out, "cyall profile ls [flags]") {
			t.Errorf("%v: code %d, out %q", args, r.code, r.out)
		}
	}
	for _, args := range [][]string{{"profile"}, {"profile", "help"}} {
		r := h.run(args...)
		if r.code != 0 || !strings.Contains(r.out, "cyall profile [command]") {
			t.Errorf("%v: code %d, out %q", args, r.code, r.out)
		}
	}
	r := h.run("pu")
	if r.code != ExitUsage || !strings.Contains(r.errOut, "put") {
		t.Errorf("typo: code %d, err %q", r.code, r.errOut)
	}
	r = h.run("put")
	if r.code != ExitUsage || !strings.Contains(r.errOut, "Usage: cyall put <key> [file]") {
		t.Errorf("missing arg: code %d, err %q", r.code, r.errOut)
	}
}

func TestEveryCommandHasHelpAndExamples(t *testing.T) {
	root := NewRootCmd(&App{})
	for _, c := range root.Commands() {
		if c.Name() == "help" || c.Name() == "completion" {
			continue
		}
		if c.Short == "" {
			t.Errorf("%s has no short help", c.CommandPath())
		}
		if c.Example == "" {
			t.Errorf("%s has no example", c.CommandPath())
		}
		for _, s := range c.Commands() {
			if s.Short == "" {
				t.Errorf("%s has no short help", s.CommandPath())
			}
			if s.Example == "" && s.Name() != "help" {
				t.Errorf("%s has no example", s.CommandPath())
			}
		}
	}
}

func TestLoginSavesProfileAndKey(t *testing.T) {
	h := newHarness(t)
	h.login(rwKey)
	f, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if f.Current != "my-app" || f.Profiles["my-app"].Project != "my-app" || f.Profiles["my-app"].Host != h.srv.URL {
		t.Fatalf("config = %+v", f)
	}
	k, _ := config.GetKey("my-app")
	if k != rwKey {
		t.Fatalf("key = %q", k)
	}
	data, _ := os.ReadFile(filepath.Join(os.Getenv("CYALL_CONFIG_DIR"), "config.toml"))
	if strings.Contains(string(data), "cyall_") {
		t.Fatal("config.toml contains a key")
	}

	// A malformed key is caught before any request.
	h.stdin = "not-a-key"
	if r := h.run("login", "--key-stdin", "--host", h.srv.URL); r.code != ExitUsage {
		t.Fatalf("bad key: %d", r.code)
	}
	// An unknown key is rejected and nothing is saved.
	h.stdin = "cyall_ZZZZZZZZZZZZZZZZ_ZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZ"
	if r := h.run("login", "--key-stdin", "--host", h.srv.URL, "--profile", "x"); r.code != ExitAuth {
		t.Fatalf("unknown key: %d %s", r.code, r.errOut)
	}
	if f, _ := config.Load(); len(f.Profiles) != 1 {
		t.Fatal("a rejected key created a profile")
	}
	// --project that disagrees with the key's project.
	h.stdin = rwKey
	if r := h.run("login", "--key-stdin", "--host", h.srv.URL, "--project", "other"); r.code != ExitUsage {
		t.Fatalf("project mismatch: %d", r.code)
	}
	// --key-stdin with no --host, CYALL_HOST or --profile host doesn't guess
	// the server.
	h.stdin = rwKey
	if r := h.run("login", "--key-stdin"); r.code != ExitUsage || !strings.Contains(r.errOut, "--host") {
		t.Fatalf("key-stdin without host: %d %s", r.code, r.errOut)
	}
	// Without a terminal and without --key-stdin, login refuses to prompt.
	if r := h.run("login", "--host", h.srv.URL); r.code != ExitUsage || !strings.Contains(r.errOut, "--key-stdin") {
		t.Fatalf("no tty: %d %s", r.code, r.errOut)
	}
}

func TestLoginOnServerWithoutWhoami(t *testing.T) {
	h := newHarness(t)
	h.srv.NoWhoami = true
	h.stdin = rwKey
	if r := h.run("login", "--key-stdin", "--host", h.srv.URL); r.code != ExitUsage || !strings.Contains(r.errOut, "--project") {
		t.Fatalf("no project: %d %s", r.code, r.errOut)
	}
	h.stdin = otherKey
	if r := h.run("login", "--key-stdin", "--host", h.srv.URL, "--project", "my-app"); r.code != ExitAuth {
		t.Fatalf("wrong project: %d %s", r.code, r.errOut)
	}
	h.login(rwKey, "--project", "my-app")
}

func TestPutGetLsRm(t *testing.T) {
	h := newHarness(t)
	h.login(rwKey)

	file := filepath.Join(h.cwd, "pr.json")
	os.WriteFile(file, []byte(`{"n":12345678901234567890,"title":"x"}`), 0o644)
	r := h.run("put", "prs/42", file)
	if r.code != 0 || !strings.Contains(r.errOut, "Created prs/42 (v1)") {
		t.Fatalf("put: %d %q", r.code, r.errOut)
	}
	// Piped get: exact bytes, big integers untouched.
	if r := h.run("get", "prs/42"); r.out != `{"n":12345678901234567890,"title":"x"}` {
		t.Fatalf("get piped = %q", r.out)
	}
	// Terminal get: pretty JSON with a final newline.
	h.tty = true
	if r := h.run("get", "prs/42"); r.out != "{\n  \"n\": 12345678901234567890,\n  \"title\": \"x\"\n}\n" {
		t.Fatalf("get tty = %q", r.out)
	}
	h.tty = false
	// --meta
	var m map[string]any
	if err := json.Unmarshal([]byte(h.run("get", "prs/42", "--meta").out), &m); err != nil || m["version"] != float64(1) {
		t.Fatalf("meta = %v %v", m, err)
	}

	// stdin body, text type, key with a space and a unicode segment.
	h.stdin = "hello\n"
	if r := h.run("put", "notes/a b/ü", "-"); r.code != 0 {
		t.Fatalf("put stdin: %d %s", r.code, r.errOut)
	}
	if v, _, _ := h.srv.Value("my-app", "notes/a b/ü"); v != "hello\n" {
		t.Fatalf("stored %q", v)
	}
	if r := h.run("put", "notes/x", "--value", "v1"); r.code != 0 {
		t.Fatal(r.errOut)
	}
	if r := h.run("put", "notes/x", "--value", "v2"); !strings.Contains(r.errOut, "Updated notes/x (v1 → v2)") {
		t.Fatalf("update msg %q", r.errOut)
	}

	// Invalid JSON and invalid keys are caught locally.
	if r := h.run("put", "x", "--json-body", "--value", "{nope"); r.code != ExitUsage {
		t.Fatalf("bad json: %d", r.code)
	}
	if r := h.run("put", "a//b", "--value", "x"); r.code != ExitUsage {
		t.Fatalf("bad key: %d", r.code)
	}

	// ls: piped keys, JSON, table.
	if r := h.run("ls", "notes/"); r.out != "notes/a b/ü\nnotes/x\n" {
		t.Fatalf("ls = %q", r.out)
	}
	var list struct{ Entries []map[string]any }
	json.Unmarshal([]byte(h.run("ls", "--json").out), &list)
	if len(list.Entries) != 3 {
		t.Fatalf("ls --json = %v", list)
	}
	h.tty = true
	if r := h.run("ls"); !strings.Contains(r.out, "KEY") || !strings.Contains(r.out, "prs/42") {
		t.Fatalf("ls table = %q", r.out)
	}
	h.tty = false

	// rm needs -y without a terminal.
	if r := h.run("rm", "notes/x"); r.code != ExitUsage {
		t.Fatalf("rm without -y: %d", r.code)
	}
	if r := h.run("rm", "-y", "notes/x", "prs/42"); r.code != 0 {
		t.Fatalf("rm: %d %s", r.code, r.errOut)
	}
	if r := h.run("get", "prs/42"); r.code != ExitNotFound {
		t.Fatalf("get deleted: %d", r.code)
	}
}

func TestPaginationFollowsNext(t *testing.T) {
	h := newHarness(t)
	h.login(rwKey)
	for i := 0; i < 1203; i++ {
		h.srv.Seed("my-app", fmt.Sprintf("k/%04d", i), "text/plain", "x")
	}
	r := h.run("ls", "k/")
	if n := strings.Count(r.out, "\n"); n != 1203 {
		t.Fatalf("got %d keys", n)
	}
	if n := strings.Count(h.run("ls", "--max", "5").out, "\n"); n != 5 {
		t.Fatalf("--max 5 gave %d", n)
	}
}

func TestExitCodes(t *testing.T) {
	h := newHarness(t)
	h.login(rwKey)
	h.run("put", "a", "--value", "1")

	if r := h.run("put", "a", "--create", "--value", "2"); r.code != ExitConflict || !strings.Contains(r.errOut, "a already exists (v1) [precondition_failed]") {
		t.Fatalf("create on existing: %d %s", r.code, r.errOut)
	}
	if r := h.run("put", "a", "--if-match", `"1-v9"`, "--value", "2"); r.code != ExitConflict {
		t.Fatalf("stale if-match: %d", r.code)
	}
	if r := h.run("get", "missing"); r.code != ExitNotFound {
		t.Fatalf("missing: %d", r.code)
	}
	// --json errors on stdout.
	r := h.run("get", "missing", "--json")
	var e map[string]any
	if json.Unmarshal([]byte(r.out), &e); e["error"] != "not_found" || e["status"] != float64(404) {
		t.Fatalf("json error = %q", r.out)
	}

	// A read-only key can't write.
	t.Setenv("CYALL_KEY", roKey)
	if r := h.run("put", "b", "--value", "x"); r.code != ExitAuth {
		t.Fatalf("read-only write: %d", r.code)
	}
	t.Setenv("CYALL_KEY", "cyall_ZZZZZZZZZZZZZZZZ_ZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZ")
	if r := h.run("get", "a"); r.code != ExitAuth || !strings.Contains(r.errOut, "cyall login") {
		t.Fatalf("revoked: %d %s", r.code, r.errOut)
	}
	t.Setenv("CYALL_KEY", "")

	// Not logged in at all.
	t.Setenv("CYALL_CONFIG_DIR", t.TempDir())
	if r := h.run("get", "a"); r.code != ExitAuth {
		t.Fatalf("no profile: %d", r.code)
	}
}

func TestEnvOnlyAndRepoFile(t *testing.T) {
	h := newHarness(t)
	// Env vars alone, no profile (a CI runner or container).
	t.Setenv("CYALL_HOST", h.srv.URL)
	t.Setenv("CYALL_PROJECT", "other")
	t.Setenv("CYALL_KEY", otherKey)
	if r := h.run("put", "ci/run", "--value", "ok"); r.code != 0 {
		t.Fatalf("env-only put: %d %s", r.code, r.errOut)
	}
	for _, v := range []string{"CYALL_HOST", "CYALL_PROJECT", "CYALL_KEY"} {
		t.Setenv(v, "")
	}

	// Two profiles; a .cyall.toml picks the non-current one.
	h.login(otherKey)
	h.login(rwKey) // current is now my-app
	repo := filepath.Join(h.cwd, "repo", "sub")
	os.MkdirAll(repo, 0o755)
	os.Mkdir(filepath.Join(h.cwd, "repo", ".git"), 0o755)
	os.WriteFile(filepath.Join(h.cwd, "repo", ".cyall.toml"), []byte("profile = \"other\"\n"), 0o644)
	h.cwd = repo
	if r := h.run("get", "ci/run"); r.out != "ok" {
		t.Fatalf("repo file profile: %d %q %s", r.code, r.out, r.errOut)
	}
	r := h.run("profile", "show", "--json")
	var s map[string]any
	json.Unmarshal([]byte(r.out), &s)
	if s["profile"] != "other" || !strings.HasSuffix(s["profileFrom"].(string), ".cyall.toml") || s["keyPrefix"] != "cyall_CCCCCCCCCCCCCCCC_…" {
		t.Fatalf("profile show = %v", s)
	}
	// --profile beats the repo file.
	if r := h.run("get", "ci/run", "-p", "my-app"); r.code != ExitNotFound {
		t.Fatalf("--profile override: %d", r.code)
	}
	// A repo file can't set a host.
	os.WriteFile(filepath.Join(h.cwd, "..", ".cyall.toml"), []byte("host = \"https://evil.example\"\n"), 0o644)
	if r := h.run("get", "ci/run"); r.code != ExitUsage || !strings.Contains(r.errOut, "unknown setting") {
		t.Fatalf("repo host: %d %s", r.code, r.errOut)
	}
}

func TestProfileCommands(t *testing.T) {
	h := newHarness(t)
	h.login(rwKey)
	h.login(otherKey, "--no-switch")
	if r := h.run("profile", "ls"); !strings.Contains(r.out, "*  my-app") || !strings.Contains(r.out, "other") {
		t.Fatalf("ls = %q", r.out)
	}
	h.run("profile", "use", "other")
	if f, _ := config.Load(); f.Current != "other" {
		t.Fatal("use didn't switch")
	}
	if r := h.run("profile", "rename", "other", "o2"); r.code != 0 {
		t.Fatal(r.errOut)
	}
	if k, _ := config.GetKey("o2"); k != otherKey {
		t.Fatal("rename lost the key")
	}
	if r := h.run("profile", "rm", "o2"); r.code != ExitUsage {
		t.Fatal("rm without -y")
	}
	h.run("profile", "rm", "-y", "o2")
	if k, _ := config.GetKey("o2"); k != "" {
		t.Fatal("rm left the key")
	}
	h.run("logout", "my-app")
	if r := h.run("get", "x", "-p", "my-app"); r.code != ExitAuth {
		t.Fatalf("after logout: %d", r.code)
	}
}

func TestStatus(t *testing.T) {
	h := newHarness(t)
	h.login(rwKey)
	r := h.run("status")
	if r.code != 0 || !strings.Contains(r.out, "agent key for project my-app, read and write") || !strings.Contains(r.out, "key id Ab12Cd34Ef56Gh78") || !strings.Contains(r.out, "cyall_Ab12Cd34Ef56Gh78_…") {
		t.Fatalf("status: %d %q %s", r.code, r.out, r.errOut)
	}
	if r := h.run("status", "--project", "other"); r.code != ExitAuth {
		t.Fatalf("status mismatch: %d", r.code)
	}
}

func TestEdit(t *testing.T) {
	h := newHarness(t)
	h.login(rwKey)
	h.tty = true
	h.srv.Seed("my-app", "roadmap", "text/markdown", "# Roadmap\n")

	// Not a terminal: refuse.
	h.tty = false
	if r := h.run("edit", "roadmap"); r.code != ExitUsage {
		t.Fatalf("edit without tty: %d", r.code)
	}
	h.tty = true

	// Unchanged: no write.
	h.editor = func(string) error { return nil }
	if r := h.run("edit", "roadmap"); !strings.Contains(r.errOut, "No changes") {
		t.Fatalf("unchanged: %q", r.errOut)
	}
	// Changed: saved with If-Match; temp file has a .md extension.
	var seenPath string
	h.editor = func(p string) error {
		seenPath = p
		return os.WriteFile(p, []byte("# Roadmap\n- ship cyall\n"), 0o600)
	}
	if r := h.run("edit", "roadmap"); r.code != 0 {
		t.Fatalf("edit: %d %s", r.code, r.errOut)
	}
	if filepath.Ext(seenPath) != ".md" {
		t.Fatalf("temp file %s", seenPath)
	}
	if v, ver, _ := h.srv.Value("my-app", "roadmap"); v != "# Roadmap\n- ship cyall\n" || ver != 2 {
		t.Fatalf("stored %q v%d", v, ver)
	}

	// New key: created.
	h.editor = func(p string) error { return os.WriteFile(p, []byte(`{"a":1}`), 0o600) }
	if r := h.run("edit", "cfg", "--type", "application/json"); r.code != 0 || !strings.Contains(r.errOut, "Created cfg") {
		t.Fatalf("edit new: %d %s", r.code, r.errOut)
	}

	// Conflict: someone saves while we edit; we merge by hand.
	h.srv.BeforePut = func() { h.srv.Seed("my-app", "roadmap", "text/markdown", "theirs\n") }
	calls := 0
	h.editor = func(p string) error {
		calls++
		if calls == 1 {
			return os.WriteFile(p, []byte("mine\n"), 0o600)
		}
		b, _ := os.ReadFile(p)
		if !strings.Contains(string(b), "<<<<<<< yours\nmine\n=======\ntheirs\n>>>>>>> theirs (v3)") {
			t.Errorf("merge file = %q", b)
		}
		return os.WriteFile(p, []byte("mine and theirs\n"), 0o600)
	}
	h.stdin = "m\n"
	if r := h.run("edit", "roadmap"); r.code != 0 {
		t.Fatalf("edit conflict: %d %s", r.code, r.errOut)
	}
	if v, ver, _ := h.srv.Value("my-app", "roadmap"); v != "mine and theirs\n" || ver != 4 {
		t.Fatalf("after merge %q v%d", v, ver)
	}

	// Conflict, abort: nothing overwritten, exit 5.
	h.srv.BeforePut = func() { h.srv.Seed("my-app", "roadmap", "text/markdown", "theirs again\n") }
	h.editor = func(p string) error { return os.WriteFile(p, []byte("mine 2\n"), 0o600) }
	h.stdin = "a\n"
	if r := h.run("edit", "roadmap"); r.code != ExitConflict {
		t.Fatalf("abort: %d", r.code)
	}
	if v, _, _ := h.srv.Value("my-app", "roadmap"); v != "theirs again\n" {
		t.Fatalf("abort overwrote: %q", v)
	}

	// Conflict, and the prompt gets EOF: the copy is kept, not deleted.
	h.srv.BeforePut = func() { h.srv.Seed("my-app", "roadmap", "text/markdown", "theirs 3\n") }
	var copyPath string
	h.editor = func(p string) error {
		copyPath = p
		return os.WriteFile(p, []byte("mine 3\n"), 0o600)
	}
	h.stdin = ""
	r := h.run("edit", "roadmap")
	if r.code == 0 || !strings.Contains(r.errOut, copyPath) {
		t.Fatalf("prompt EOF: %d %s", r.code, r.errOut)
	}
	if b, err := os.ReadFile(copyPath); err != nil || string(b) != "mine 3\n" {
		t.Fatalf("copy after prompt EOF: %q %v", b, err)
	}
	os.RemoveAll(filepath.Dir(copyPath))

	// --type on an existing entry saves the new type even with the body unchanged.
	h.srv.BeforePut = nil
	_, before, _ := h.srv.Value("my-app", "roadmap")
	h.editor = func(string) error { return nil }
	if r := h.run("edit", "roadmap", "--type", "text/plain"); r.code != 0 || strings.Contains(r.errOut, "No changes") {
		t.Fatalf("type-only edit: %d %s", r.code, r.errOut)
	}
	if _, after, _ := h.srv.Value("my-app", "roadmap"); after != before+1 {
		t.Fatalf("type-only edit not saved: v%d → v%d", before, after)
	}
}

func TestReviewFixes(t *testing.T) {
	h := newHarness(t)

	// A .cyall.toml naming a profile this machine lacks doesn't block
	// env-only use (CI).
	os.WriteFile(filepath.Join(h.cwd, ".cyall.toml"), []byte("profile = \"nope\"\n"), 0o644)
	t.Setenv("CYALL_HOST", h.srv.URL)
	t.Setenv("CYALL_PROJECT", "my-app")
	t.Setenv("CYALL_KEY", rwKey)
	if r := h.run("put", "ci/x", "--value", "ok"); r.code != 0 {
		t.Fatalf("env with missing repo profile: %d %s", r.code, r.errOut)
	}
	// Without the env, the missing profile is still reported.
	t.Setenv("CYALL_HOST", "")
	if r := h.run("get", "ci/x"); r.code != ExitUsage || !strings.Contains(r.errOut, `profile "nope"`) {
		t.Fatalf("missing repo profile without env: %d %s", r.code, r.errOut)
	}
	// --profile naming a missing profile always fails.
	t.Setenv("CYALL_HOST", h.srv.URL)
	if r := h.run("get", "ci/x", "-p", "nope2"); r.code != ExitUsage {
		t.Fatalf("missing --profile: %d", r.code)
	}

	// get returns a JSON entry's exact bytes, whitespace included.
	body := "{\"a\": 1}\n"
	h.srv.Seed("my-app", "cfg", "application/json", body)
	if r := h.run("get", "cfg"); r.out != body {
		t.Fatalf("get json = %q", r.out)
	}

	// Keys are counted in UTF-16 units, as the server counts them.
	if r := h.run("put", strings.Repeat("界", 100), "--value", "x"); r.code != 0 {
		t.Fatalf("100-char CJK key: %d %s", r.code, r.errOut)
	}
	if r := h.run("put", strings.Repeat("界", 256), "--value", "x"); r.code != ExitUsage {
		t.Fatalf("256-char key: %d", r.code)
	}

	// edit: the temp file stays in its folder whatever the key holds, and
	// [o]verwrite saves without reopening the editor.
	h.tty = true
	h.srv.Seed("my-app", `..\..\q?x`, "text/plain", "old\n")
	h.srv.BeforePut = func() { h.srv.Seed("my-app", `..\..\q?x`, "text/plain", "theirs\n") }
	calls := 0
	h.editor = func(p string) error {
		calls++
		if b := filepath.Base(p); strings.ContainsAny(b, `\?`) || filepath.Base(filepath.Dir(p)) == "." {
			t.Errorf("temp path %s", p)
		}
		return os.WriteFile(p, []byte("mine\n"), 0o600)
	}
	h.stdin = "o\n"
	if r := h.run("edit", `..\..\q?x`); r.code != 0 {
		t.Fatalf("overwrite: %d %s", r.code, r.errOut)
	}
	if calls != 1 {
		t.Fatalf("editor opened %d times", calls)
	}
	if v, _, _ := h.srv.Value("my-app", `..\..\q?x`); v != "mine\n" {
		t.Fatalf("after overwrite %q", v)
	}
}

func TestSplitCommandLine(t *testing.T) {
	got := splitCommandLine(`"C:\Program Files\ed.exe" -w`)
	if len(got) != 2 || got[0] != `C:\Program Files\ed.exe` || got[1] != "-w" {
		t.Fatalf("split = %q", got)
	}
	if got := splitCommandLine("  "); len(got) != 1 {
		t.Fatalf("blank = %q", got)
	}
}

func TestReviewRound2Fixes(t *testing.T) {
	h := newHarness(t)
	h.login(rwKey)

	// --json: one document on stdout, even when the command fails after
	// writing its result.
	r := h.run("status", "--project", "other", "--json")
	var v map[string]any
	if r.code != ExitAuth || json.Unmarshal([]byte(r.out), &v) != nil || v["server"] == nil {
		t.Fatalf("status --json: %d %q", r.code, r.out)
	}
	h.srv.Seed("my-app", "a", "text/plain", "x")
	r = h.run("rm", "-y", "a", "missing", "--json")
	if r.code != ExitNotFound || json.Unmarshal([]byte(r.out), &v) != nil || v["deleted"] == nil {
		t.Fatalf("rm --json: %d %q", r.code, r.out)
	}

	// Entry keys with dot segments are refused before any request.
	for _, k := range []string{"a/../b", "./b", "a/."} {
		if r := h.run("rm", "-y", k); r.code != ExitUsage {
			t.Fatalf("rm %s: %d %s", k, r.code, r.errOut)
		}
	}

	// edit keeps the temp file name short for long keys.
	long := strings.Repeat("k", 250)
	h.editor = func(p string) error {
		if len(filepath.Base(p)) > 100 {
			t.Errorf("temp name %d bytes", len(filepath.Base(p)))
		}
		return os.WriteFile(p, []byte("new\n"), 0o600)
	}
	h.tty = true
	if r := h.run("edit", long); r.code != 0 {
		t.Fatalf("edit long key: %d %s", r.code, r.errOut)
	}
	h.tty = false

	// logout with no argument logs out of the profile in use, not just the
	// current one.
	h.stdin = otherKey
	if r := h.run("login", "--key-stdin", "--host", h.srv.URL, "--no-switch"); r.code != 0 {
		t.Fatalf("login other: %d %s", r.code, r.errOut)
	}
	t.Setenv("CYALL_PROFILE", "other")
	if r := h.run("logout"); r.code != 0 || !strings.Contains(r.errOut, "profile other") {
		t.Fatalf("logout: %d %s", r.code, r.errOut)
	}
	t.Setenv("CYALL_PROFILE", "")
	if k, _ := config.GetKey("my-app"); k != rwKey {
		t.Fatalf("my-app's key was removed")
	}

	// login --profile <existing> without --host reuses that profile's host.
	h.stdin = otherKey
	if r := h.run("login", "--key-stdin", "--profile", "other"); r.code != 0 || !strings.Contains(r.errOut, h.srv.URL) {
		t.Fatalf("re-login: %d %s", r.code, r.errOut)
	}
	// So does CYALL_HOST.
	t.Setenv("CYALL_HOST", h.srv.URL)
	h.stdin = otherKey
	if r := h.run("login", "--key-stdin", "--profile", "fresh"); r.code != 0 || !strings.Contains(r.errOut, h.srv.URL) {
		t.Fatalf("login with CYALL_HOST: %d %s", r.code, r.errOut)
	}
	t.Setenv("CYALL_HOST", "")

	// status on a server without /v1/whoami still checks the key.
	h.srv.NoWhoami = true
	if r := h.run("status", "-p", "my-app"); r.code != 0 || !strings.Contains(r.out, "works for project my-app") {
		t.Fatalf("old server status: %d %q %s", r.code, r.out, r.errOut)
	}
	if r := h.run("status", "-p", "my-app", "--project", "other"); r.code != ExitAuth {
		t.Fatalf("old server, wrong project: %d %q", r.code, r.out)
	}
}

func TestPutEmptyStdinAndTimeout(t *testing.T) {
	h := newHarness(t)
	h.login(rwKey)
	if r := h.run("put", "notes/keep", "--value", "hello\n"); r.code != 0 {
		t.Fatal(r.errOut)
	}
	// Implicit stdin that's empty is refused; an explicit - stores it.
	if r := h.run("put", "notes/keep"); r.code != ExitUsage || !strings.Contains(r.errOut, "stdin was empty") {
		t.Fatalf("empty implicit stdin: %d %s", r.code, r.errOut)
	}
	if v, _, _ := h.srv.Value("my-app", "notes/keep"); v != "hello\n" {
		t.Fatalf("empty stdin overwrote the entry: %q", v)
	}
	if r := h.run("put", "scratch/empty", "-"); r.code != 0 {
		t.Fatalf("explicit empty stdin: %d %s", r.code, r.errOut)
	}
	// --timeout 0 means no limit; a negative one is a usage error.
	if r := h.run("put", "scratch/t0", "--value", "x", "--timeout", "0"); r.code != 0 {
		t.Fatalf("--timeout 0: %d %s", r.code, r.errOut)
	}
	if r := h.run("put", "scratch/t0", "--value", "x", "--timeout", "-1s"); r.code != ExitUsage {
		t.Fatalf("--timeout -1s: %d %s", r.code, r.errOut)
	}
}

func TestReviewRound6(t *testing.T) {
	h := newHarness(t)

	// A failed save names the kept copy, even when the error is an API error.
	h.srv.Seed("my-app", "roadmap", "text/markdown", "v1\n")
	h.login(roKey)
	var copyPath string
	h.editor = func(p string) error {
		copyPath = p
		return os.WriteFile(p, []byte("mine\n"), 0o600)
	}
	h.tty = true
	r := h.run("edit", "roadmap")
	h.tty = false
	if r.code == 0 || copyPath == "" || !strings.Contains(r.errOut, copyPath) || !strings.Contains(r.errOut, "[insufficient_scope]") {
		t.Fatalf("edit with read-only key: %d %s", r.code, r.errOut)
	}
	if b, err := os.ReadFile(copyPath); err != nil || string(b) != "mine\n" {
		t.Fatalf("copy after failed save: %q %v", b, err)
	}
	os.RemoveAll(filepath.Dir(copyPath))

	// put --if-match on an entry deleted since that ETag doesn't say "already exists".
	h.login(rwKey)
	r = h.run("put", "gone", "--value", "x", "--if-match", `"999-v1"`)
	if r.code != ExitConflict || strings.Contains(r.errOut, "already exists") || !strings.Contains(r.errOut, "gone was deleted") {
		t.Fatalf("if-match on deleted entry: %d %s", r.code, r.errOut)
	}
}

type failTransport struct{}

func (failTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("no network in tests")
}

// login --key-stdin --profile <name> uses that profile's host even when it is
// the default server, rather than refusing for want of a --host.
func TestLoginKeyStdinProfileOnDefaultHost(t *testing.T) {
	h := newHarness(t)
	f, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	f.Profiles["prod"] = config.Profile{Host: DefaultHost, Project: "my-app"}
	if err := f.Save(); err != nil {
		t.Fatal(err)
	}
	h.http = &http.Client{Transport: failTransport{}}
	h.stdin = rwKey
	r := h.run("login", "--key-stdin", "--profile", "prod")
	if r.code == ExitUsage || strings.Contains(r.errOut, "no terminal") {
		t.Fatalf("login refused the profile's default host: %d %s", r.code, r.errOut)
	}
	if !strings.Contains(r.errOut, "no network in tests") {
		t.Fatalf("login didn't try the profile's host: %d %s", r.code, r.errOut)
	}
}

// slowReader waits before giving its data, like a user typing slowly.
type slowReader struct {
	delay time.Duration
	data  io.Reader
	once  bool
}

func (s *slowReader) Read(p []byte) (int, error) {
	if !s.once {
		time.Sleep(s.delay)
		s.once = true
	}
	return s.data.Read(p)
}

// --timeout bounds each request, not the time spent answering a prompt.
func TestLoginTimeoutExcludesPrompt(t *testing.T) {
	h := newHarness(t)
	h.srv.NoWhoami = true
	h.tty = true
	h.in = &slowReader{delay: 400 * time.Millisecond, data: strings.NewReader("my-app\n")}
	r := h.run("login", "--host", h.srv.URL, "--timeout", "200ms")
	if r.code != 0 {
		t.Fatalf("slow project key answer: %d %s", r.code, r.errOut)
	}
}

// A paste that didn't take is asked for again instead of ending login.
func TestLoginAsksAgainForKey(t *testing.T) {
	h := newHarness(t)
	h.tty = true
	h.secrets = []string{"", "ls -la", "  " + rwKey + "\n"}
	r := h.run("login", "--host", h.srv.URL)
	if r.code != 0 || !strings.Contains(r.errOut, "No key was entered") || !strings.Contains(r.errOut, "should start with cyall_") {
		t.Fatalf("third try: %d %s", r.code, r.errOut)
	}
	if strings.Contains(r.errOut, "ls -la") {
		t.Fatalf("a rejected answer was printed: %s", r.errOut)
	}
	h.secrets = []string{"", "", ""}
	if r := h.run("login", "--host", h.srv.URL); r.code != ExitUsage || strings.Count(r.errOut, "API key (input hidden)") != 3 {
		t.Fatalf("three empty answers: %d %s", r.code, r.errOut)
	}
}

// A key pasted at the Server question is refused without being sent or shown.
func TestLoginKeyAtServerPrompt(t *testing.T) {
	h := newHarness(t)
	h.tty = true
	requests := 0
	h.http = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		requests++
		return nil, errors.New("unexpected request")
	})}
	h.stdin = rwKey + "\n"
	r := h.run("login")
	if r.code != ExitUsage || !strings.Contains(r.errOut, "not a server address") {
		t.Fatalf("%d %s", r.code, r.errOut)
	}
	if requests != 0 || strings.Contains(r.out+r.errOut, rwKey) {
		t.Fatalf("the key was used as a host (%d requests): %s", requests, r.errOut)
	}
}

// A key given where something else belongs is never printed, and one given as
// a server address is never sent.
func TestMisplacedKeyIsHidden(t *testing.T) {
	h := newHarness(t)
	h.login(rwKey)
	secret := rwKey[len("cyall_"):]
	check := func(name string, r result) {
		t.Helper()
		if r.code == 0 || strings.Contains(r.out+r.errOut, secret) {
			t.Errorf("%s: code %d, out %q, err %q", name, r.code, r.out, r.errOut)
		}
	}
	for _, args := range [][]string{
		{"get", "a", "--host", rwKey},
		{"get", "a", "--host", "Bearer " + rwKey, "--json"},
		{"get", "a", "--profile", rwKey},
		{"get", "a", "--project", rwKey, "--json"},
		{"get", rwKey, "-v"},
		{"login", "--key-stdin", "--host", rwKey},
		{"profile", "use", rwKey},
		{rwKey},
	} {
		check(strings.Join(args[:len(args)-1], " "), h.run(args...))
	}
	t.Setenv("CYALL_HOST", rwKey)
	check("CYALL_HOST", h.run("status"))
	t.Setenv("CYALL_HOST", "")

	h.tty = true
	for _, answer := range []string{rwKey, `"` + rwKey + `"`, "Bearer " + rwKey, "export CYALL_KEY=" + rwKey} {
		h.stdin = answer + "\n"
		r := h.run("login")
		check("Server question", r)
		if r.code != ExitUsage || strings.Contains(r.errOut, "input hidden") {
			t.Errorf("answer accepted: %d %s", r.code, r.errOut)
		}
	}
}

func TestLoginEmptyStdin(t *testing.T) {
	h := newHarness(t)
	for _, in := range []string{"", "\n"} {
		h.stdin = in
		r := h.run("login", "--key-stdin", "--host", h.srv.URL)
		if r.code != ExitUsage || !strings.Contains(r.errOut, "without --key-stdin") {
			t.Fatalf("stdin %q: %d %s", in, r.code, r.errOut)
		}
	}
}

func TestLoginDoesNotReplaceProfileForAnotherHost(t *testing.T) {
	h := newHarness(t)
	f, _ := config.Load()
	f.Profiles["my-app"] = config.Profile{Host: "https://contextyall.example", Project: "my-app"}
	f.Current = "my-app"
	if err := f.Save(); err != nil {
		t.Fatal(err)
	}
	if err := config.SetKey("my-app", roKey); err != nil {
		t.Fatal(err)
	}
	h.stdin = rwKey
	r := h.run("login", "--key-stdin", "--host", h.srv.URL)
	if r.code != ExitUsage || !strings.Contains(r.errOut, "--profile") {
		t.Fatalf("login over another host's profile: %d %s", r.code, r.errOut)
	}
	if k, _ := config.GetKey("my-app"); k != roKey {
		t.Fatal("the other host's key was replaced")
	}
	if f, _ := config.Load(); f.Profiles["my-app"].Host != "https://contextyall.example" {
		t.Fatal("the profile's host was replaced")
	}
	// Naming the profile replaces it on purpose.
	h.login(rwKey, "--profile", "my-app")
	if k, _ := config.GetKey("my-app"); k != rwKey {
		t.Fatal("--profile didn't replace the key")
	}
	// Logging in again to the same host updates the profile.
	h.login(rwKey)
	// A name differing only in case is refused.
	h.stdin = rwKey
	if r := h.run("login", "--key-stdin", "--host", h.srv.URL, "--profile", "My-App"); r.code != ExitUsage {
		t.Fatalf("case twin: %d %s", r.code, r.errOut)
	}
}

func TestProfileRenameCaseOnly(t *testing.T) {
	h := newHarness(t)
	h.login(rwKey)
	h.login(otherKey, "--no-switch")
	if r := h.run("profile", "rename", "my-app", "My-App"); r.code != 0 {
		t.Fatal(r.errOut)
	}
	if k, _ := config.GetKey("My-App"); k != rwKey {
		t.Fatal("case-only rename lost the key")
	}
	if r := h.run("profile", "rename", "other", "MY-APP"); r.code != ExitUsage {
		t.Fatalf("rename onto a case twin: %d %s", r.code, r.errOut)
	}
}

func TestSafeText(t *testing.T) {
	for in, want := range map[string]string{
		"plain\ttext\nline\r\n": "plain\ttext\nline\r\n",
		"\x1b]0;title\x07hi":    "^[]0;title^Ghi",
		"over\rwrite":           "over^Mwrite",
		"lone\x9b2J byte":       "lone<0x9B>2J byte",
		"del\x7f c1\u009b31m":   "del^? c1<U+009B>31m",
		"émoji ✓ \xff bad utf8": "émoji ✓ \xff bad utf8",
	} {
		if got := string(safeText([]byte(in))); got != want {
			t.Errorf("safeText(%q) = %q, want %q", in, got, want)
		}
	}
	if got := safeLine("a\nb\tc\r\nd"); got != "a^Jb^Ic^M^Jd" {
		t.Errorf("safeLine = %q", got)
	}
}

func TestGetStripsEscapesOnTerminal(t *testing.T) {
	h := newHarness(t)
	h.login(rwKey)
	body := "\x1b[2J\x1b]0;pwned\x07hello"
	h.stdin = body
	if r := h.run("put", "banner", "-"); r.code != 0 {
		t.Fatal(r.errOut)
	}
	if r := h.run("get", "banner"); r.out != body {
		t.Fatalf("piped get changed the bytes: %q", r.out)
	}
	h.tty = true
	if r := h.run("get", "banner"); r.out != "^[[2J^[]0;pwned^Ghello\n" {
		t.Fatalf("tty get = %q", r.out)
	}
	if r := h.run("get", "banner", "--raw"); r.out != body+"\n" {
		t.Fatalf("tty get --raw = %q", r.out)
	}
}

func TestSavedKeyNotSentToAnotherHost(t *testing.T) {
	h := newHarness(t)
	h.login(rwKey)
	called := false
	h.http = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		called = true
		return nil, errors.New("must not be called")
	})}
	r := h.run("get", "a", "--host", "https://elsewhere.example")
	if r.code != ExitAuth || !strings.Contains(r.errOut, "CYALL_KEY") || called {
		t.Fatalf("--host elsewhere: %d %s (request sent: %v)", r.code, r.errOut, called)
	}
	if strings.Contains(r.errOut, rwKey) {
		t.Fatal("printed the key")
	}
	h.http = nil
	// The profile's own host, spelled with a trailing slash, still works.
	h.stdin = "x"
	if r := h.run("put", "a", "-", "--host", h.srv.URL+"/"); r.code != 0 {
		t.Fatalf("own host: %d %s", r.code, r.errOut)
	}
	// Plain http to anything but this machine is refused.
	if r := h.run("get", "a", "--host", "http://elsewhere.example"); r.code != ExitUsage || !strings.Contains(r.errOut, "https") {
		t.Fatalf("plain http: %d %s", r.code, r.errOut)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
