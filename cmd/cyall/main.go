// Command cyall is the command-line client for ContextY'all.
package main

import (
	"os"

	"github.com/DrewAPicture/contextyall-cli/internal/cli"
)

// Set by the release build with -ldflags "-X main.version=...".
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	cli.Version, cli.Commit, cli.Date = version, commit, date
	os.Exit(cli.Execute(cli.NewApp(), os.Args[1:]))
}
