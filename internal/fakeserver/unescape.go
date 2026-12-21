package fakeserver

import "net/url"

func pathUnescape(s string) (string, error) { return url.PathUnescape(s) }
