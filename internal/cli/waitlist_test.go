package cli

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/DrewAPicture/cyall-cli/internal/fakeserver"
)

var ada = []string{"--first-name", "Ada", "--last-name", "Lovelace", "--email", "ada@example.com"}

func (h *harness) waitlist(args ...string) result {
	return h.run(append([]string{"waitlist", "--host", h.srv.URL}, args...)...)
}

func TestWaitlistFlags(t *testing.T) {
	h := newHarness(t)
	// A saved key must not go along: the fake refuses a signup with one.
	h.login(rwKey)
	t.Setenv("CYALL_KEY", rwKey)
	r := h.waitlist("--first-name", " Zoë ", "--last-name", "O'Brien", "--email", "Zoe@Example.com", "--note", "Roadmaps")
	if r.code != 0 || r.out != "" || !strings.Contains(r.errOut, "You're on the list") {
		t.Fatalf("code %d, out %q, err %q", r.code, r.out, r.errOut)
	}
	want := fakeserver.Signup{FirstName: "Zoë", LastName: "O'Brien", Email: "zoe@example.com", Note: "Roadmaps", Source: "cyall-cli"}
	if got := h.srv.Signups["zoe@example.com"]; got != want {
		t.Errorf("saved %+v", got)
	}
}

func TestWaitlistJSON(t *testing.T) {
	h := newHarness(t)
	r := h.waitlist(append(ada, "--json")...)
	var out map[string]string
	if err := json.Unmarshal([]byte(r.out), &out); err != nil || r.code != 0 || out["status"] != "joined" {
		t.Fatalf("code %d, out %q", r.code, r.out)
	}
	r = h.waitlist("--first-name", "Ada", "--last-name", "R2", "--email", "nope", "--json")
	var bad struct {
		Error    string
		Fields   map[string]string
		ExitCode int
	}
	if err := json.Unmarshal([]byte(r.out), &bad); err != nil {
		t.Fatal(err)
	}
	if r.code != ExitUsage || bad.Error != "invalid_signup" || bad.ExitCode != ExitUsage || len(bad.Fields) != 2 {
		t.Errorf("code %d, out %q", r.code, r.out)
	}
	if !strings.Contains(r.errOut, "--last-name: Use only letters") || !strings.Contains(r.errOut, "--email: Enter an email") {
		t.Errorf("err %q", r.errOut)
	}
}

func TestWaitlistNoTerminal(t *testing.T) {
	h := newHarness(t)
	r := h.waitlist("--first-name", "Ada")
	if r.code != ExitUsage || !strings.Contains(r.errOut, "pass --last-name, --email") {
		t.Errorf("code %d, err %q", r.code, r.errOut)
	}
}

func TestWaitlistPrompts(t *testing.T) {
	h := newHarness(t)
	h.tty = true
	// An empty answer is asked again at once; one the server refuses is asked
	// again after it, and only that one.
	h.stdin = "\nAda\nLovelace\nnope\nScan results\nada@example.com\n"
	r := h.waitlist()
	if r.code != 0 {
		t.Fatalf("code %d, err %q", r.code, r.errOut)
	}
	if strings.Count(r.errOut, "First name: ") != 2 || strings.Count(r.errOut, "Last name: ") != 1 || strings.Count(r.errOut, "Email: ") != 2 {
		t.Errorf("err %q", r.errOut)
	}
	if got := h.srv.Signups["ada@example.com"]; got.Note != "Scan results" || got.LastName != "Lovelace" {
		t.Errorf("saved %+v", got)
	}

	h.stdin = "a\nb\nc\n"
	r = h.waitlist("--first-name", "Ada", "--last-name", "Lovelace", "--email", "nope", "--note", "")
	if r.code != ExitUsage || strings.Count(r.errOut, "Email: ") != 2 {
		t.Errorf("gave up wrong: code %d, err %q", r.code, r.errOut)
	}
}

func TestWaitlistRefusals(t *testing.T) {
	h := newHarness(t)
	for code, want := range map[string]struct {
		exit int
		msg  string
	}{
		"waitlist_closed":      {ExitServer, "isn't open yet"},
		"waitlist_unavailable": {ExitServer, "couldn't save your place"},
		"rate_limited":         {ExitFailure, "Wait ten minutes"},
	} {
		h.srv.WaitlistError = code
		if r := h.waitlist(ada...); r.code != want.exit || !strings.Contains(r.errOut, want.msg) {
			t.Errorf("%s: code %d, err %q", code, r.code, r.errOut)
		}
	}
	h.srv.WaitlistError = ""
	r := h.waitlist("--first-name", "Ada", "--last-name", "Lovelace", "--email", rwKey)
	if r.code != ExitUsage || !strings.Contains(r.errOut, "Nothing was sent") || strings.Contains(r.errOut, rwKey) {
		t.Errorf("key as an answer: code %d, err %q", r.code, r.errOut)
	}
	if len(h.srv.Signups) != 0 {
		t.Errorf("saved %v", h.srv.Signups)
	}
}

// The waitlist is at the public server, not at whatever server the current
// profile points to.
func TestWaitlistIgnoresTheProfile(t *testing.T) {
	h := newHarness(t)
	h.login(rwKey)
	h.http = h.srv.Client()
	h.http.Transport = refuseTransport{}
	r := h.run(append([]string{"waitlist"}, ada...)...)
	if r.code != ExitServer || !strings.Contains(r.errOut, "contextyall.dev") {
		t.Errorf("code %d, err %q", r.code, r.errOut)
	}
}

// refuseTransport fails every request, so a test never reaches the network.
type refuseTransport struct{}

func (refuseTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("no network in tests")
}
