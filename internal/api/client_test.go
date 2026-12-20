package api

import "testing"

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
