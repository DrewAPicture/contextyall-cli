package cli

import (
	"runtime"

	"github.com/DrewAPicture/contextyall-cli/internal/api"
)

// Exit codes. Scripts and agents rely on these: keep them stable.
const (
	ExitOK       = 0
	ExitFailure  = 1 // anything not below
	ExitUsage    = 2 // bad flags, arguments or input; HTTP 400
	ExitNotFound = 3 // HTTP 404
	ExitAuth     = 4 // HTTP 401 or 403, or no key configured
	ExitConflict = 5 // HTTP 412: changed by someone else, or already exists
	ExitServer   = 6 // HTTP 5xx, timeout, DNS or TLS failure
	ExitTooLarge = 7 // HTTP 413
)

// ExitError is an error with an exit code and a message for people.
type ExitError struct {
	Code int
	Msg  string
	API  *api.Error // set when the server answered
	// Usage, when set, is printed after the message (a command's usage line).
	Usage string
}

func (e *ExitError) Error() string { return e.Msg }

func usageErr(msg string) *ExitError { return &ExitError{Code: ExitUsage, Msg: msg} }

func codeForStatus(status int) int {
	switch {
	case status == 400 || status == 415:
		return ExitUsage
	case status == 401 || status == 403:
		return ExitAuth
	case status == 404:
		return ExitNotFound
	case status == 412:
		return ExitConflict
	case status == 413:
		return ExitTooLarge
	case status >= 500:
		return ExitServer
	}
	return ExitFailure
}

func isWindows() bool { return runtime.GOOS == "windows" }
