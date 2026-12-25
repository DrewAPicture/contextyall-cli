package main

import (
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DrewAPicture/cyall-cli/internal/cli"
)

func build(t *testing.T) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "site")
	if _, err := Build(".", out, "https://example.com/docs"); err != nil {
		t.Fatal(err)
	}
	return out
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Every command has a page, and its page shows every one of its flags.
func TestEveryCommandIsDocumented(t *testing.T) {
	out := build(t)
	for _, c := range cli.NewRootCmd(&cli.App{}).Commands() {
		if c.Name() == "help" {
			continue
		}
		md := read(t, filepath.Join(out, c.Name()+".md"))
		if !strings.HasPrefix(md, "# cyall "+c.Name()+"\n") {
			t.Errorf("%s.md isn't the page for cyall %s", c.Name(), c.Name())
		}
		for _, sub := range c.Commands() {
			if sub.Name() != "help" && !strings.Contains(md, "\ncyall "+c.Name()+" "+sub.Name()) {
				t.Errorf("%s.md doesn't show the usage of %s", c.Name(), sub.CommandPath())
			}
		}
		if c.HasLocalFlags() && c.LocalNonPersistentFlags().HasAvailableFlags() && !strings.Contains(md, "| Flag |") {
			t.Errorf("%s.md has no flag table", c.Name())
		}
	}
}

// Each page has a Markdown twin with its directives filled in and the site's
// display hints left out.
func TestMarkdownTwins(t *testing.T) {
	out := build(t)
	pages, _ := filepath.Glob(filepath.Join(out, "*.html"))
	if len(pages) < 15 {
		t.Fatalf("only %d pages", len(pages))
	}
	for _, p := range pages {
		name := strings.TrimSuffix(filepath.Base(p), ".html")
		if name == "404" {
			continue
		}
		md := read(t, filepath.Join(out, name+".md"))
		if strings.Contains(md, "<!--") || strings.Contains(md, "```bash big") {
			t.Errorf("%s.md still has site markup", name)
		}
		if !strings.Contains(read(t, p), `href="`+name+`.md"`) {
			t.Errorf("%s.html doesn't link to %s.md", name, name)
		}
	}
	if md := read(t, filepath.Join(out, "login.md")); !strings.Contains(md, "`--key-stdin`") {
		t.Error("login.md is missing --key-stdin")
	}
}

func TestBrokenLinksFail(t *testing.T) {
	p, err := parsePage("a", "# A\n\nSee [b](b.md#nope).\n")
	if err != nil {
		t.Fatal(err)
	}
	b, err := parsePage("b", "# B\n\nHi.\n\n## Yes\n")
	if err != nil {
		t.Fatal(err)
	}
	if err := fixLinks(p, map[string]*page{"a": p, "b": b}); err == nil {
		t.Fatal("a link to a missing section passed")
	}
}

// A build replaces an earlier build, but never a folder of anything else.
func TestBuildKeepsOtherFolders(t *testing.T) {
	out := build(t)
	if _, err := Build(".", out, "/"); err != nil {
		t.Fatalf("building over an earlier build: %v", err)
	}
	dir := t.TempDir()
	mine := filepath.Join(dir, "mine.md")
	if err := os.WriteFile(mine, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Build(".", dir, "/"); err == nil {
		t.Error("built over a folder that isn't a build")
	}
	if read(t, mine) != "keep" {
		t.Error("the file in it changed")
	}
}

// An empty -out, such as from an unset variable, must not write the site into
// the source folder and mark it as a build that's safe to delete.
func TestBuildRefusesEmptyOut(t *testing.T) {
	src := t.TempDir()
	if err := os.CopyFS(src, os.DirFS(".")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(src)
	if _, err := Build(".", "", "/"); err == nil {
		t.Error("built into the source folder")
	}
	if _, err := os.Stat(buildMarker); err == nil {
		t.Error("the source folder is marked as a build")
	}
}

func TestServeLikePages(t *testing.T) {
	h := pagesHandler(build(t))
	for path, want := range map[string]int{"/": 200, "/install": 200, "/install.md": 200, "/index.md": 200, "/nope": 404, "/../go.mod": 404} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/", nil)
		r.URL.Path = path
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("%s: got %d, want %d", path, w.Code, want)
		}
	}
}

// The safe-update script must stop when a read fails: an empty ETag makes
// put unconditional in cyall 0.1.0.
func TestUpdateScriptStopsOnFailedRead(t *testing.T) {
	md := read(t, filepath.Join(build(t), "conflicts.md"))
	_, script, _ := strings.Cut(md, "## Update from a script")
	_, script, _ = strings.Cut(script, "```bash\n")
	script, _, _ = strings.Cut(script, "```")
	sh, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash")
	}
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("no jq")
	}
	dir := t.TempDir()
	// A cyall whose reads fail, and which records any put.
	fake := "#!/bin/sh\n[ \"$1\" = put ] && touch put-ran && exit 0\nexit 6\n"
	if err := os.WriteFile(filepath.Join(dir, "cyall"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(sh, "-c", script)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := cmd.Run(); err == nil {
		t.Error("the script succeeded though its reads failed")
	}
	if _, err := os.Stat(filepath.Join(dir, "put-ran")); err == nil {
		t.Error("the script wrote the entry though its reads failed")
	}
}
