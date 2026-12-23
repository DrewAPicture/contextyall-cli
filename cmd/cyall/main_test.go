package main

import "testing"

func TestIsRelease(t *testing.T) {
	for v, want := range map[string]bool{
		"v1.2.3":                               true,
		"v1.3.0-rc.1":                          true,
		"v0.0.0-20261223085216-1ae31c3059f8":   false,
		"v1.2.4-0.20261223085216-1ae31c3059f8": false,
		"v1.2.3+dirty":                         false,
		"(devel)":                              false,
		"":                                     false,
	} {
		if got := isRelease(v); got != want {
			t.Errorf("isRelease(%q) = %v, want %v", v, got, want)
		}
	}
}
