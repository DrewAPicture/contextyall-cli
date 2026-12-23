// Command docs builds the cyall reference site from the Markdown in content/.
//
// Each page is written twice: name.html, which GitHub Pages serves at /name,
// and name.md, so adding .md to a page's address gives its Markdown. The home
// page's is index.md.
//
//	go run . -out _site        build once
//	go run . -serve :8080      build, then serve it the way GitHub Pages does
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	out := flag.String("out", "_site", "folder to write the site to; must be new, empty or an earlier build, which is replaced")
	base := flag.String("base-url", "https://drewapicture.github.io/cyall-cli/", "the site's public address")
	serve := flag.String("serve", "", "after building, serve the site on this address, such as :8080")
	flag.Parse()
	log.SetFlags(0)

	if *serve != "" {
		*base = "/"
	}
	n, err := Build(".", *out, *base)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Built %d pages in %s\n", n, *out)
	if *serve != "" {
		fmt.Printf("Serving on %s\n", *serve)
		log.Fatal(http.ListenAndServe(*serve, pagesHandler(*out)))
	}
}

// pagesHandler serves dir as GitHub Pages does: /name finds name.html, and
// anything missing gets 404.html.
func pagesHandler(dir string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Clean against "/" first, so the path can't leave dir.
		path := filepath.Join(dir, filepath.Clean("/"+r.URL.Path))
		if strings.HasSuffix(r.URL.Path, "/") {
			path = filepath.Join(path, "index.html")
		}
		for _, p := range []string{path, path + ".html"} {
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				if strings.HasSuffix(p, ".md") {
					w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
				}
				body, err := os.ReadFile(p)
				if err != nil {
					break
				}
				if w.Header().Get("Content-Type") == "" {
					w.Header().Set("Content-Type", contentType(p))
				}
				_, _ = w.Write(body)
				return
			}
		}
		body, _ := os.ReadFile(filepath.Join(dir, "404.html"))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write(body)
	})
}

func contentType(p string) string {
	switch filepath.Ext(p) {
	case ".css":
		return "text/css; charset=utf-8"
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".json":
		return "application/json"
	}
	return "text/html; charset=utf-8"
}
