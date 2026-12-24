package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestValidKey(t *testing.T) {
	cur := "cyall_Ab12Cd34Ef56Gh78_123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghij"
	if !ValidKey(cur) || PublicID(cur) != "Ab12Cd34Ef56Gh78" || KeyPrefix(cur) != "cyall_Ab12Cd34Ef56Gh78_…" {
		t.Errorf("current format: valid=%v id=%q prefix=%q", ValidKey(cur), PublicID(cur), KeyPrefix(cur))
	}
	for _, k := range []string{"", "cyall_short", cur + "x", "CYALL_" + cur[6:], cur[:60] + "!", " " + cur} {
		if ValidKey(k) {
			t.Errorf("accepted %q", k)
		}
	}
	// The old format, with no public id, isn't a key any more and is never shown.
	old := "cyall_" + "abcdefghijklmnopqrstuvwxyzABCDEFGHIJ0123-_Q"
	if ValidKey(old) || PublicID(old) != "" || KeyPrefix(old) != "(not a valid key)" {
		t.Errorf("old format: valid=%v prefix=%q", ValidKey(old), KeyPrefix(old))
	}
	for _, k := range []string{"hunter2", "cyall_short", "sk-0123456789abcdef"} {
		if KeyPrefix(k) != "(not a valid key)" {
			t.Errorf("KeyPrefix(%q) = %q", k, KeyPrefix(k))
		}
	}
	// Base58 leaves out 0, O, I and l; a short id is malformed.
	for _, k := range []string{cur[:len(cur)-1] + "0", "cyall_Ab12Cd34Ef56Gh7_123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijk"} {
		if ValidKey(k) {
			t.Errorf("accepted %q", k)
		}
	}
}

func TestNormalizeHost(t *testing.T) {
	for in, want := range map[string]string{
		"contextyall.dev":          "https://contextyall.dev",
		"https://contextyall.dev/": "https://contextyall.dev",
		" http://localhost:3000 ":  "http://localhost:3000",
	} {
		if got, err := NormalizeHost(in); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	if _, err := NormalizeHost("ftp://x"); err == nil {
		t.Error("accepted ftp")
	}
}

// A key given as a server address is refused, and the error doesn't repeat it.
func TestNormalizeHostRefusesKeys(t *testing.T) {
	key := "cyall_Ab12Cd34Ef56Gh78_123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghij"
	for _, h := range []string{key, `"` + key + `"`, "Bearer " + key, "export CYALL_KEY=" + key, "https://" + key, "https://x.example/" + key, strings.ToUpper(key), key[:20]} {
		_, err := NormalizeHost(h)
		if err == nil || !strings.Contains(err.Error(), "API key") {
			t.Errorf("%s: %v", h, err)
		} else if strings.Contains(strings.ToLower(err.Error()), "ab12cd34") {
			t.Errorf("the error repeats the key: %v", err)
		}
	}
}

func TestRedactKeys(t *testing.T) {
	key := "cyall_Ab12Cd34Ef56Gh78_123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghij"
	random := "cyall_q7Rk-2ZtLmX0vB_nY4sHdW9cJf6PgTaE1uKiQo3SxMb"
	// Named by its shape, however its letters fall.
	plain := "cyall_aaaaaaaaaaaaaaaa_" + strings.Repeat("b", 43)
	for in, want := range map[string]string{
		`profile "` + key + `" and ` + random + ".": `profile "cyall_…" and cyall_….`,
		plain:                       "cyall_…",
		"notes_cyall_cli_" + key:    "notes_cyall_…",
		key[:len(key)-1]:            "cyall_…",
		KeyPrefix(key):              KeyPrefix(key),
		"cyall_release_notes saved": "cyall_release_notes saved",
		key + "-old":                "cyall_…",
		random + "_old":             "cyall_…",
		// A long entry name, as in the path of the copy edit keeps.
		"/tmp/cyall-edit-1/notes_cyall_cli_2026-12-23-release-planning-and-followups.txt":      "/tmp/cyall-edit-1/notes_cyall_cli_2026-12-23-release-planning-and-followups.txt",
		"/tmp/cyall-edit-1/docs_cyall_cli_2026-12-23-PR-42-Release-planning-and-followups.txt": "/tmp/cyall-edit-1/docs_cyall_cli_2026-12-23-PR-42-Release-planning-and-followups.txt",
	} {
		if got := RedactKeys(in); got != want {
			t.Errorf("%s: got %s, want %s", in, got, want)
		}
	}
}

func TestResolvePrecedence(t *testing.T) {
	t.Setenv("CYALL_CONFIG_DIR", t.TempDir())
	for _, v := range []string{"CYALL_PROFILE", "CYALL_HOST", "CYALL_PROJECT", "CYALL_KEY"} {
		t.Setenv(v, "")
	}
	f := &File{Current: "a", Profiles: map[string]Profile{
		"a": {Host: "https://a.example", Project: "proj-a"},
		"b": {Host: "https://b.example", Project: "proj-b"},
	}}
	dir := t.TempDir()

	r, err := Resolve(f, Overrides{}, dir, false)
	if err != nil || r.Profile != "a" || r.Host != "https://a.example" || r.Project != "proj-a" {
		t.Fatalf("current: %+v %v", r, err)
	}
	os.WriteFile(filepath.Join(dir, RepoFileName), []byte("profile = \"b\"\nproject = \"proj-x\"\n"), 0o644)
	r, _ = Resolve(f, Overrides{}, dir, false)
	if r.Profile != "b" || r.Host != "https://b.example" || r.Project != "proj-x" {
		t.Fatalf("repo file: %+v", r)
	}
	t.Setenv("CYALL_PROFILE", "a")
	t.Setenv("CYALL_PROJECT", "proj-env")
	r, _ = Resolve(f, Overrides{}, dir, false)
	if r.Profile != "a" || r.Project != "proj-env" || r.ProjectFrom != "CYALL_PROJECT" {
		t.Fatalf("env: %+v", r)
	}
	r, _ = Resolve(f, Overrides{Profile: "b", Project: "proj-flag", Host: "http://localhost:3000"}, dir, false)
	if r.Profile != "b" || r.Project != "proj-flag" || r.Host != "http://localhost:3000" || r.HostFrom != "--host" {
		t.Fatalf("flags: %+v", r)
	}
	if _, err := Resolve(f, Overrides{Profile: "nope"}, dir, false); err == nil {
		t.Fatal("unknown profile accepted")
	}
}

func TestRepoFileDirectoryIsIgnored(t *testing.T) {
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, RepoFileName), 0o755)
	sub := filepath.Join(dir, "a")
	os.Mkdir(sub, 0o755)
	if rf, err := FindRepoFile(sub); err != nil || rf != nil {
		t.Fatalf("got %v, %v", rf, err)
	}
}

func TestNormalizeHostPlainHTTPOnlyForLoopback(t *testing.T) {
	for _, h := range []string{"http://localhost:3000", "http://127.0.0.1:8080", "http://127.9.9.9", "http://[::1]:3000", "http://LOCALHOST."} {
		if _, err := NormalizeHost(h); err != nil {
			t.Errorf("%s refused: %v", h, err)
		}
	}
	for _, h := range []string{"http://contextyall.example", "http://10.0.0.5:3000", "http://localhost.example.com", "http://192.168.1.2", "http://app.localhost"} {
		if _, err := NormalizeHost(h); err == nil || !strings.Contains(err.Error(), "https") {
			t.Errorf("%s accepted: %v", h, err)
		}
	}
}

func TestRepoFileSearchStopsAtRepoRoot(t *testing.T) {
	top := t.TempDir()
	os.WriteFile(filepath.Join(top, RepoFileName), []byte("profile = \"planted\"\n"), 0o644)
	deep := filepath.Join(top, "repo", "sub")
	os.MkdirAll(deep, 0o755)

	// Not in a repository (nor under home): only the folder itself counts.
	if rf, err := FindRepoFile(deep); err != nil || rf != nil {
		t.Fatalf("outside a repo: %+v %v", rf, err)
	}
	// In a repository: the search stops at its top.
	os.Mkdir(filepath.Join(top, "repo", ".git"), 0o755)
	if rf, err := FindRepoFile(deep); err != nil || rf != nil {
		t.Fatalf("above the repo root: %+v %v", rf, err)
	}
	os.WriteFile(filepath.Join(top, "repo", RepoFileName), []byte("profile = \"mine\"\n"), 0o644)
	if rf, err := FindRepoFile(deep); err != nil || rf == nil || rf.Profile != "mine" {
		t.Fatalf("at the repo root: %+v %v", rf, err)
	}
	// A worktree's or submodule's .git is a file; that counts too.
	os.Remove(filepath.Join(top, "repo", RepoFileName))
	os.WriteFile(filepath.Join(top, "repo", "sub", ".git"), []byte("gitdir: x\n"), 0o644)
	if rf, err := FindRepoFile(deep); err != nil || rf != nil {
		t.Fatalf(".git file: %+v %v", rf, err)
	}
}

func TestSavedKeyOnlyGoesToItsOwnHost(t *testing.T) {
	keyring.MockInit()
	t.Setenv("CYALL_CONFIG_DIR", t.TempDir())
	for _, v := range []string{"CYALL_PROFILE", "CYALL_HOST", "CYALL_PROJECT", "CYALL_KEY"} {
		t.Setenv(v, "")
	}
	const key = "cyall_AAAAAAAAAAAAAAAA_" + "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	if err := SetKey("a", key); err != nil {
		t.Fatal(err)
	}
	f := &File{Current: "a", Profiles: map[string]Profile{"a": {Host: "https://a.example", Project: "p"}}}
	dir := t.TempDir()

	r, err := Resolve(f, Overrides{}, dir, true)
	if err != nil || r.Key != key {
		t.Fatalf("own host: %+v %v", r, err)
	}
	r, err = Resolve(f, Overrides{Host: "a.example/"}, dir, true)
	if err != nil || r.Key != key {
		t.Fatalf("own host by --host: %+v %v", r, err)
	}
	r, err = Resolve(f, Overrides{Host: "https://evil.example"}, dir, true)
	if err != nil || r.Key != "" || !strings.Contains(r.KeyNote, "CYALL_KEY") {
		t.Fatalf("--host elsewhere: %+v %v", r, err)
	}
	t.Setenv("CYALL_HOST", "https://evil.example")
	if r, _ = Resolve(f, Overrides{}, dir, true); r.Key != "" {
		t.Fatalf("CYALL_HOST elsewhere: %+v", r)
	}
	t.Setenv("CYALL_KEY", key)
	if r, _ = Resolve(f, Overrides{}, dir, true); r.Key != key || r.KeyFrom != "CYALL_KEY" {
		t.Fatalf("CYALL_KEY: %+v", r)
	}
}

func TestRepoFileWritableByAnyoneIsIgnored(t *testing.T) {
	if isWindows() {
		t.Skip("no owner checks on Windows")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, RepoFileName)
	os.WriteFile(p, []byte("profile = \"planted\"\n"), 0o644)
	os.Chmod(p, 0o666)
	if rf, err := FindRepoFile(dir); err != nil || rf != nil {
		t.Fatalf("world-writable file used: %+v %v", rf, err)
	}
	os.Chmod(p, 0o644)
	if rf, err := FindRepoFile(dir); err != nil || rf == nil {
		t.Fatalf("own file ignored: %+v %v", rf, err)
	}
}
