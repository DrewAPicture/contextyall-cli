package api

import (
	"context"
	"encoding/json"
	"net/http"
)

// Signup is a request to join the beta waitlist.
type Signup struct {
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	Email     string `json:"email"`
	Note      string `json:"note,omitempty"`
	Source    string `json:"source,omitempty"`
}

// JoinWaitlist calls POST /v1/waitlist, which takes no API key. A signup the
// server refuses is an Error with code invalid_signup and a message for each
// field in Fields.
func (c *Client) JoinWaitlist(ctx context.Context, s Signup) error {
	body, err := json.Marshal(s)
	if err != nil {
		return err
	}
	h := http.Header{}
	h.Set("Content-Type", "application/json")
	_, _, err = c.do(ctx, http.MethodPost, c.Host+"/v1/waitlist", body, h)
	return err
}
