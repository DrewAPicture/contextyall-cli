// Package cli holds cyall's commands.
package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/DrewAPicture/cyall-cli/internal/api"
	"github.com/DrewAPicture/cyall-cli/internal/config"
	"golang.org/x/term"
)

// Build info, set by main from -ldflags.
var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

// App is everything a command touches outside itself, so tests can swap it.
type App struct {
	In          io.Reader
	Out, Err    io.Writer
	StdinTTY    bool
	StdoutTTY   bool
	Color       bool
	Getwd       func() (string, error)
	HTTP        *http.Client
	RunEditor   func(path string) error
	ReadSecret  func() (string, error)
	stdinReader *bufio.Reader

	// Global flags.
	profile, host, project  string
	jsonOut, quiet, noColor bool
	verbose                 bool
	timeout                 time.Duration

	// wroteJSON is set once a --json result is on stdout, so a later error
	// doesn't add a second JSON document after it.
	wroteJSON bool
}

// NewApp wires the real terminal, network and editor.
func NewApp() *App {
	a := &App{
		In:        os.Stdin,
		Out:       os.Stdout,
		Err:       os.Stderr,
		StdinTTY:  term.IsTerminal(int(os.Stdin.Fd())),
		StdoutTTY: term.IsTerminal(int(os.Stdout.Fd())),
		Getwd:     os.Getwd,
		HTTP:      &http.Client{CheckRedirect: api.NoRedirects},
	}
	a.Color = a.StdoutTTY && os.Getenv("NO_COLOR") == ""
	a.RunEditor = runEditor
	a.ReadSecret = func() (string, error) {
		b, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(a.Err)
		return string(b), err
	}
	return a
}

// Interactive is true when prompts may be shown: both stdin and stdout are terminals.
func (a *App) Interactive() bool { return a.StdinTTY && a.StdoutTTY }

func (a *App) infof(format string, args ...any) {
	if !a.quiet {
		fmt.Fprintln(a.Err, safeString(config.RedactKeys(fmt.Sprintf(format, args...))))
	}
}

func (a *App) prompt(label, def string) (string, error) {
	label = config.RedactKeys(label)
	if def != "" {
		fmt.Fprintf(a.Err, "%s [%s]: ", label, def)
	} else {
		fmt.Fprintf(a.Err, "%s: ", label)
	}
	if a.stdinReader == nil {
		a.stdinReader = bufio.NewReader(a.In)
	}
	line, err := a.stdinReader.ReadString('\n')
	if err != nil && (line == "" || !errors.Is(err, io.EOF)) {
		return "", err
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return def, nil
	}
	return line, nil
}

// ctx bounds one request by --timeout. A timeout of 0 means no limit.
func (a *App) ctx() (context.Context, context.CancelFunc) {
	if a.timeout <= 0 {
		return context.WithCancel(context.Background())
	}
	return context.WithTimeout(context.Background(), a.timeout)
}

// resolve picks the settings for a command, without checking the key.
func (a *App) resolve(needKey bool) (*config.Resolved, *config.File, error) {
	f, err := config.Load()
	if err != nil {
		return nil, nil, err
	}
	wd, err := a.Getwd()
	if err != nil {
		return nil, nil, err
	}
	r, err := config.Resolve(f, config.Overrides{Profile: a.profile, Host: a.host, Project: a.project}, wd, needKey)
	if err != nil {
		return nil, nil, usageErr(err.Error())
	}
	return r, f, nil
}

// client builds an API client for entry commands, which need all three of
// host, project and key.
func (a *App) client() (*api.Client, *config.Resolved, error) {
	r, _, err := a.resolve(true)
	if err != nil {
		return nil, nil, err
	}
	switch {
	case r.Host == "" && r.Profile == "":
		return nil, nil, &ExitError{Code: ExitAuth, Msg: "not logged in: run cyall login, or set CYALL_HOST, CYALL_PROJECT and CYALL_KEY"}
	case r.Host == "":
		return nil, nil, usageErr("no host set: use --host or CYALL_HOST, or cyall login")
	case r.Project == "":
		return nil, nil, usageErr("no project set: use --project or CYALL_PROJECT, or cyall login")
	case r.Key == "" && r.KeyNote != "":
		return nil, nil, &ExitError{Code: ExitAuth, Msg: "no API key: " + r.KeyNote}
	case r.Key == "":
		who := "this profile"
		if r.Profile != "" {
			who = "profile " + r.Profile
		}
		return nil, nil, &ExitError{Code: ExitAuth, Msg: fmt.Sprintf("no API key for %s: run cyall login, or set CYALL_KEY", who)}
	}
	return a.newClient(r.Host, r.Project, r.Key), r, nil
}

func (a *App) newClient(host, project, key string) *api.Client {
	c := &api.Client{Host: host, Project: project, Key: key, HTTP: a.HTTP, UserAgent: "cyall/" + Version}
	if a.verbose {
		c.Trace = func(format string, args ...any) {
			fmt.Fprintln(a.Err, config.RedactKeys(fmt.Sprintf(format, args...)))
		}
	}
	return c
}

// apiErr turns a client error into an ExitError with a plain message.
func apiErr(err error, key string) error {
	var ae *api.Error
	if errors.As(err, &ae) {
		subject := key
		if subject == "" {
			subject = "request"
		}
		msg := ""
		code := codeForStatus(ae.Status)
		switch {
		case ae.Code == "missing_token":
			msg = "no API key was sent"
		case ae.Code == "invalid_token":
			msg = "the API key was rejected: it's revoked or mistyped. Run cyall login to save a new one"
		case ae.Code == "insufficient_scope":
			msg = fmt.Sprintf("this key doesn't have the permission %s needs (%s)", subject, ae.Required)
		case ae.Code == "not_found" && key != "":
			msg = fmt.Sprintf("%s not found (or the key belongs to another project)", key)
		case ae.Code == "not_found":
			msg = "not found (is the project right for this key?)"
		case ae.Code == "precondition_failed" && ae.CurrentVersion != nil:
			msg = fmt.Sprintf("%s was changed by someone else (now v%d)", subject, *ae.CurrentVersion)
		case ae.Code == "precondition_failed":
			// No current version: the entry is gone (an If-Match on an
			// entry deleted since that ETag). put --create says "already
			// exists" itself.
			msg = fmt.Sprintf("%s was deleted by someone else", subject)
		case ae.Code == "entry_too_large":
			msg = fmt.Sprintf("%s is larger than the server allows", subject)
		case ae.Code == "invalid_key":
			msg = fmt.Sprintf("%q isn't a valid entry key", key)
		case ae.Code == "invalid_json":
			msg = "the body isn't valid JSON"
		case ae.Code == "invalid_utf8", ae.Code == "unsupported_charset":
			msg = "the body must be UTF-8 text"
		case ae.Code == "invalid_content_type":
			msg = "invalid content type"
		case ae.Status >= 300 && ae.Status < 400 && ae.Location != "":
			msg = fmt.Sprintf("the server redirected the request to %s; cyall doesn't follow redirects, so set the host to the address it should use (cyall login --host, or CYALL_HOST)", ae.Location)
		case ae.Status >= 300 && ae.Status < 400:
			msg = "the server redirected the request; check the host"
		case ae.Status >= 500:
			msg = "the server had an error"
		default:
			msg = "the server refused the request"
		}
		return &ExitError{Code: code, Msg: msg, API: ae}
	}
	var ne net.Error
	if errors.As(err, &ne) || errors.Is(err, context.DeadlineExceeded) {
		return &ExitError{Code: ExitServer, Msg: err.Error()}
	}
	return &ExitError{Code: ExitServer, Msg: err.Error()}
}

func runEditor(path string) error {
	ed := os.Getenv("VISUAL")
	if ed == "" {
		ed = os.Getenv("EDITOR")
	}
	if strings.TrimSpace(ed) == "" {
		if isWindows() {
			ed = "notepad"
		} else {
			ed = "vi"
		}
	}
	cmd := editorCommand(ed, path)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("editor %q failed: %w", ed, err)
	}
	return nil
}

// editorCommand builds the command that opens path in ed, which may be a
// program path with spaces, or a command line with arguments and quotes.
func editorCommand(ed, path string) *exec.Cmd {
	ed = strings.TrimSpace(ed)
	if p, err := exec.LookPath(ed); err == nil {
		return exec.Command(p, path)
	}
	if !isWindows() {
		// As git does: let the shell parse the command line.
		return exec.Command("sh", "-c", ed+` "$@"`, ed, path)
	}
	parts := splitCommandLine(ed)
	return exec.Command(parts[0], append(parts[1:], path)...)
}

// splitCommandLine splits a command line on spaces outside double or
// single quotes, removing the quotes. It never returns an empty slice for a
// non-blank line.
func splitCommandLine(s string) []string {
	var parts []string
	var cur strings.Builder
	var quote rune
	inWord := false
	for _, r := range s {
		switch {
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			cur.WriteRune(r)
		case r == '"' || (r == '\'' && !isWindows()):
			quote, inWord = r, true
		case r == ' ' || r == '\t':
			if inWord {
				parts = append(parts, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteRune(r)
			inWord = true
		}
	}
	if inWord {
		parts = append(parts, cur.String())
	}
	if len(parts) == 0 {
		parts = []string{s}
	}
	return parts
}
