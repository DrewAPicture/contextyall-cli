package fakeserver

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
)

// Signup is a person on the fake's waitlist.
type Signup struct{ FirstName, LastName, Email, Note, Source string }

var (
	personName = regexp.MustCompile(`^\p{L}[\p{L}\p{M}'’.\- ]*$`)
	emailAddr  = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[a-z]{2,}$`)
)

// waitlist answers POST /v1/waitlist. The field rules are close to the real
// server's, not the same.
func (s *Server) waitlist(w http.ResponseWriter, r *http.Request) {
	if s.WaitlistError != "" {
		status := http.StatusServiceUnavailable
		if s.WaitlistError == "rate_limited" {
			status = http.StatusTooManyRequests
		}
		errJSON(w, status, s.WaitlistError)
		return
	}
	if r.Header.Get("Authorization") != "" {
		// The real server ignores a key; a client must not send one.
		errJSON(w, http.StatusTeapot, "key_sent")
		return
	}
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		errJSON(w, http.StatusUnsupportedMediaType, "unsupported_media_type")
		return
	}
	var in Signup
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		errJSON(w, http.StatusBadRequest, "bad_request")
		return
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	bad := map[string]string{}
	for name, v := range map[string]*string{"firstName": &in.FirstName, "lastName": &in.LastName} {
		*v = strings.TrimSpace(*v)
		if !personName.MatchString(*v) {
			bad[name] = "Use only letters, spaces, hyphens, apostrophes and periods, starting with a letter."
		}
	}
	if !emailAddr.MatchString(in.Email) {
		bad["email"] = "Enter an email address like name@example.com."
	}
	if len(bad) > 0 {
		errJSON(w, http.StatusBadRequest, "invalid_signup", "fields", bad)
		return
	}
	if s.Signups == nil {
		s.Signups = map[string]Signup{}
	}
	s.Signups[in.Email] = in
	writeJSON(w, http.StatusOK, map[string]string{"status": "joined"})
}
