package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidKey(t *testing.T) {
	good := "cyall_" + "abcdefghijklmnopqrstuvwxyzABCDEFGHIJ0123-_Q"
	if !ValidKey(good) {
		t.Fatal("good key rejected")
	}
	for _, k := range []string{"", "cyall_short", good + "x", "CYALL_" + good[6:], good[:48] + "!", " " + good} {
		if ValidKey(k) {
			t.Errorf("accepted %q", k)
		}
	}
	if KeyPrefix(good) != "cyall_abcdef…" || PublicID(good) != "" {
		t.Errorf("legacy prefix %q", KeyPrefix(good))
	}
	cur := "cyall_Ab12Cd34Ef56Gh78_123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghij"
	if !ValidKey(cur) || PublicID(cur) != "Ab12Cd34Ef56Gh78" || KeyPrefix(cur) != "cyall_Ab12Cd34Ef56Gh78_…" {
		t.Errorf("current format: valid=%v id=%q prefix=%q", ValidKey(cur), PublicID(cur), KeyPrefix(cur))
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
