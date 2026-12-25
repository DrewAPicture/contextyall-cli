package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEntryPath(t *testing.T) {
	for in, want := range map[string]string{
		"prs/42":      "prs/42",
		"notes/a b/ü": "notes/a%20b/%C3%BC",
		"q?x#y/100%":  "q%3Fx%23y/100%25",
	} {
		if got := EntryPath(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestRedirectIsAnError(t *testing.T) {
	var gets int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			gets++
			w.Write([]byte(`{}`))
			return
		}
		http.Redirect(w, r, "https://elsewhere.example"+r.URL.Path, http.StatusMovedPermanently)
	}))
	defer srv.Close()
	c := &Client{Host: srv.URL, Project: "p", Key: "k"}
	err := c.Delete(context.Background(), "a", "")
	var ae *Error
	if !errors.As(err, &ae) || ae.Status != 301 || !strings.HasPrefix(ae.Location, "https://elsewhere.example/") {
		t.Fatalf("Delete err = %v", err)
	}
	if gets != 0 {
		t.Fatalf("redirect followed as GET")
	}
}

func TestUpsertBodyIsNotEscaped(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = r.Method + " " + string(b)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	c := &Client{Host: srv.URL, Project: "p", Key: "k"}
	u := Upsert{Match: "id", Set: json.RawMessage(`{"id":1,"html":"<b>&</b>"}`), SetOnInsert: json.RawMessage(`{"n":"<i>"}`)}
	if _, _, err := c.Upsert(context.Background(), "a", u, ""); err != nil {
		t.Fatal(err)
	}
	want := `PATCH {"upsert":{"match":"id","set":{"id":1,"html":"<b>&</b>"},"setOnInsert":{"n":"<i>"}}}`
	if got != want {
		t.Fatalf("sent %s, want %s", got, want)
	}
}

func TestSplicedValue(t *testing.T) {
	data := []byte(`{"key":"k","value": {"a": 1}` + "\n}")
	if got := splicedValue(data, []byte(`{"a": 1}`)); string(got) != " {\"a\": 1}\n" {
		t.Fatalf("spliced = %q", got)
	}
}
