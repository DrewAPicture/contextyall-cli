package main

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/DrewAPicture/cyall-cli/internal/cli"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// directive is a comment in a content file that's replaced with text from the
// real command, so usage lines and flags can't drift from the code:
//
//	<!-- usage put -->        the usage line
//	<!-- flags put -->        a table of the command's own flags
//	<!-- global-flags -->     a table of the flags every command takes
var directive = regexp.MustCompile(`(?m)^<!-- (usage|flags|global-flags)((?: [a-z]+)*) -->$`)

func expand(src string) (string, error) {
	root := cli.NewRootCmd(&cli.App{})
	root.InitDefaultCompletionCmd()
	var failed error
	out := directive.ReplaceAllStringFunc(src, func(s string) string {
		m := directive.FindStringSubmatch(s)
		if m[1] == "global-flags" {
			return flagTable(root.PersistentFlags())
		}
		path := strings.Fields(m[2])
		cmd, rest, err := root.Find(path)
		if err != nil || len(rest) > 0 || cmd == root {
			failed = fmt.Errorf("%s names no command", s)
			return s
		}
		if m[1] == "flags" {
			return flagTable(cmd.LocalNonPersistentFlags())
		}
		return "```text\n" + usageLine(cmd) + "\n```"
	})
	if failed == nil && strings.Contains(out, "<!--") {
		failed = fmt.Errorf("unknown comment directive: %s", strings.SplitN(out[strings.Index(out, "<!--"):], "\n", 2)[0])
	}
	return out, failed
}

func usageLine(cmd *cobra.Command) string {
	if cmd.Name() == "completion" {
		return "cyall completion bash|zsh|fish|powershell"
	}
	line := cmd.UseLine()
	if !cmd.HasAvailableLocalFlags() {
		line = strings.TrimSuffix(line, " [flags]")
	}
	return line
}

func flagTable(fs *pflag.FlagSet) string {
	var b strings.Builder
	b.WriteString("| Flag | What it does |\n| --- | --- |\n")
	fs.VisitAll(func(f *pflag.Flag) {
		if f.Hidden || f.Name == "help" || f.Name == "version" {
			return
		}
		name := "`--" + f.Name
		// The value's type, unless the flag is a plain switch.
		if kind, _ := pflag.UnquoteUsage(f); kind != "" {
			name += " <" + kind + ">"
		}
		name += "`"
		if f.Shorthand != "" {
			name = "`-" + f.Shorthand + "`, " + name
		}
		_, usage := pflag.UnquoteUsage(f)
		usage = strings.ToUpper(usage[:1]) + usage[1:]
		if f.DefValue != "" && f.DefValue != "false" && f.DefValue != "0" {
			usage += " (default " + f.DefValue + ")"
		}
		usage = strings.ReplaceAll(usage, "|", `\|`)
		fmt.Fprintf(&b, "| %s | %s. |\n", name, usage)
	})
	return strings.TrimRight(b.String(), "\n")
}
