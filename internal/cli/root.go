package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/DrewAPicture/cyall-cli/internal/config"
	"github.com/spf13/cobra"
)

const (
	groupEntries = "entries"
	groupSetup   = "setup"
)

// NewRootCmd builds the cyall command tree for an App.
func NewRootCmd(a *App) *cobra.Command {
	root := &cobra.Command{
		Use:   "cyall",
		Short: "Read and write ContextY'all entries from the command line",
		Long: `cyall reads and writes the entries in a ContextY'all project: notes, PR
summaries, roadmaps or any other text or JSON, stored under keys like prs/42.

Start with cyall login, which saves a profile (a host, a project and an API
key). Keys are kept in your OS credential store, never in a file.`,
		Example: `  cyall login
  cyall put notes/hello notes.md
  cyall get notes/hello
  cyall ls notes/
  cyall edit roadmap`,
		SilenceErrors: true,
		SilenceUsage:  true,
		Version:       Version,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			if a.noColor {
				a.Color = false
			}
			if a.timeout < 0 {
				return &ExitError{Code: ExitUsage, Msg: fmt.Sprintf("--timeout %s is negative; use 0 for no limit", a.timeout), Usage: cmd.UseLine()}
			}
			return nil
		},
	}
	root.SetVersionTemplate("cyall {{.Version}}\n")
	root.SetIn(a.In)
	root.SetOut(a.Out)
	root.SetErr(a.Err)

	pf := root.PersistentFlags()
	pf.StringVarP(&a.profile, "profile", "p", "", "profile to use (default: the current profile)")
	pf.StringVar(&a.host, "host", "", "server URL, overriding the profile's")
	pf.StringVar(&a.project, "project", "", "project key, overriding the profile's")
	pf.BoolVar(&a.jsonOut, "json", false, "print machine-readable JSON on stdout")
	pf.BoolVarP(&a.quiet, "quiet", "q", false, "print nothing on stderr except errors")
	pf.BoolVar(&a.noColor, "no-color", false, "turn off colour (also NO_COLOR)")
	pf.BoolVarP(&a.verbose, "verbose", "v", false, "log each request and response to stderr (keys are never shown)")
	pf.DurationVar(&a.timeout, "timeout", 30*time.Second, "give up on a request after this long (0 for no limit)")

	root.AddGroup(
		&cobra.Group{ID: groupEntries, Title: "Entries:"},
		&cobra.Group{ID: groupSetup, Title: "Setup:"},
	)
	for _, c := range []*cobra.Command{newGetCmd(a), newPutCmd(a), newEditCmd(a), newRmCmd(a), newLsCmd(a)} {
		c.GroupID = groupEntries
		root.AddCommand(c)
	}
	for _, c := range []*cobra.Command{newLoginCmd(a), newLogoutCmd(a), newProfileCmd(a), newStatusCmd(a), newWaitlistCmd(a)} {
		c.GroupID = groupSetup
		root.AddCommand(c)
	}
	root.AddCommand(newVersionCmd(a))
	root.SetCompletionCommandGroupID("")
	root.SetHelpCommandGroupID("")

	root.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		return &ExitError{Code: ExitUsage, Msg: err.Error(), Usage: cmd.UseLine()}
	})
	addGroupHelp(root)
	return root
}

// addGroupHelp gives every command that has subcommands its own help
// subcommand, so `cyall profile help ls` works like `cyall help profile ls`.
// Cobra only adds one to the root.
func addGroupHelp(c *cobra.Command) {
	for _, sub := range c.Commands() {
		if sub.HasSubCommands() {
			parent := sub
			parent.AddCommand(&cobra.Command{
				Use:   "help [command]",
				Short: "Help about any " + parent.Name() + " command",
				Args:  cobra.ArbitraryArgs,
				ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
					var names []string
					for _, s := range parent.Commands() {
						if s.IsAvailableCommand() && s.Name() != "help" {
							names = append(names, s.Name())
						}
					}
					return names, cobra.ShellCompDirectiveNoFileComp
				},
				RunE: func(cmd *cobra.Command, args []string) error {
					target, _, err := parent.Find(args)
					if err != nil || target == nil || len(args) == 0 {
						return parent.Help()
					}
					return target.Help()
				},
			})
			addGroupHelp(sub)
		}
	}
}

// Execute runs cyall and returns the process exit code.
func Execute(a *App, args []string) int {
	root := NewRootCmd(a)
	root.SetArgs(args)
	cmd, err := root.ExecuteC()
	if err == nil {
		return ExitOK
	}
	var ee *ExitError
	if !errors.As(err, &ee) {
		code := ExitFailure
		usage := ""
		// Cobra's own errors: unknown command, wrong number of arguments.
		if msg := err.Error(); strings.HasPrefix(msg, "unknown command") || strings.Contains(msg, "arg(s)") || strings.HasPrefix(msg, "unknown flag") {
			code = ExitUsage
			if cmd != nil && !strings.HasPrefix(msg, "unknown command") {
				usage = cmd.UseLine()
			}
		}
		ee = &ExitError{Code: code, Msg: err.Error(), Usage: usage}
	}
	// A message can repeat an argument, which may be a key given in the
	// wrong place, such as --profile cyall_….
	msg := config.RedactKeys(ee.Msg)
	// Messages can carry server text and entry keys: keep escape sequences
	// out of the terminal.
	fmt.Fprintf(a.Err, "cyall: %s", safeString(strings.TrimRight(msg, "\n")))
	if ee.API != nil && ee.API.Code != "" {
		fmt.Fprintf(a.Err, " [%s]", safeString(ee.API.Code))
	}
	fmt.Fprintln(a.Err)
	if ee.Usage != "" {
		fmt.Fprintf(a.Err, "Usage: %s\nRun '%s --help' for more.\n", ee.Usage, commandPath(ee.Usage))
	}
	// With --json, stdout holds exactly one document: when the command has
	// already written its result (status, or rm part-way through), the error
	// goes only to stderr and the exit code.
	if a.jsonOut && !a.wroteJSON {
		out := map[string]any{"error": "cli_error", "message": msg, "exitCode": ee.Code}
		if ee.API != nil {
			out["status"] = ee.API.Status
			if ee.API.Code != "" {
				out["error"] = ee.API.Code
			}
			if ee.API.CurrentVersion != nil {
				out["currentVersion"] = *ee.API.CurrentVersion
			}
			if len(ee.API.Fields) > 0 {
				out["fields"] = ee.API.Fields
			}
		}
		_ = json.NewEncoder(a.Out).Encode(out)
	}
	return ee.Code
}

// commandPath takes "cyall put <key> [file] [flags]" to "cyall put".
func commandPath(useLine string) string {
	var out []string
	for _, f := range strings.Fields(useLine) {
		if strings.ContainsAny(f, "<[") {
			break
		}
		out = append(out, f)
	}
	return strings.Join(out, " ")
}

func newVersionCmd(a *App) *cobra.Command {
	return &cobra.Command{
		Use:     "version",
		Short:   "Print the cyall version",
		Example: "  cyall version\n  cyall version --json",
		Args:    noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.jsonOut {
				return writeJSON(a, map[string]string{"version": Version, "commit": Commit, "date": Date})
			}
			fmt.Fprintf(a.Out, "cyall %s (commit %s, built %s)\n", Version, Commit, Date)
			return nil
		},
	}
}
