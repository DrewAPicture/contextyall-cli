// Command cyall is the command-line client for ContextY'all.
package main

import (
	"os"
	"runtime/debug"

	"github.com/DrewAPicture/cyall-cli/internal/cli"
)

// Set by the release build with -ldflags "-X main.version=...".
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	if version == "dev" {
		// go install module@vX.Y.Z records the module version instead.
		if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
			version = info.Main.Version
		}
	}
	cli.Version, cli.Commit, cli.Date = version, commit, date
	os.Exit(cli.Execute(cli.NewApp(), os.Args[1:]))
}
