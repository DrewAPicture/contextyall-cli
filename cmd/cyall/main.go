// Command cyall is the command-line client for ContextY'all.
package main

import (
	"os"
	"regexp"
	"runtime/debug"
	"strings"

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
		// go install module@vX.Y.Z records the module version. Local
		// builds record a pseudo-version (v0.0.0-...) or (devel): keep "dev".
		if info, ok := debug.ReadBuildInfo(); ok && isRelease(info.Main.Version) {
			version = strings.TrimPrefix(info.Main.Version, "v")
		}
	}
	cli.Version, cli.Commit, cli.Date = version, commit, date
	os.Exit(cli.Execute(cli.NewApp(), os.Args[1:]))
}

// releaseVersion matches vX.Y.Z and vX.Y.Z-prerelease, but not Go's
// pseudo-versions (vX.Y.Z-0.yyyymmddhhmmss-abcdef / v0.0.0-yyyymmdd...)
// or +dirty builds.
var releaseVersion = regexp.MustCompile(`^v\d+\.\d+\.\d+(-[0-9A-Za-z.]+)?$`)

var pseudoVersion = regexp.MustCompile(`\d{14}-[0-9a-f]{12}$`)

func isRelease(v string) bool {
	return releaseVersion.MatchString(v) && !pseudoVersion.MatchString(v)
}
