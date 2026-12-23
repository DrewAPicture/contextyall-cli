package main

import (
	"net/http/httptest"
	"os"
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
