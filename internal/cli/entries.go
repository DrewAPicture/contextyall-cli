package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/DrewAPicture/cyall-cli/internal/api"
	"github.com/spf13/cobra"
)

func newGetCmd(a *App) *cobra.Command {
	var meta, raw bool
	var outFile string
	cmd := &cobra.Command{
		Use:   "get <key>",
		Short: "Print an entry",
		Long: `Print an entry's body.

Piped or written with -o, the body is the exact stored bytes. On a terminal,
JSON is pretty-printed, a final newline is added if the body lacks one, and
control characters that could take over the terminal (escape sequences) are
shown as ^[ and the like instead. --raw prints the exact bytes on a terminal
too. --meta (or --json) prints a JSON envelope with the version, ETag, content type
and timestamps instead.`,
		Example: `  cyall get prs/42
  cyall get prs/42 --meta
  cyall get roadmap -o roadmap.md
  cyall get config | jq .owner
  cyall get banner --raw`,
		Args:              rangeArgs(1, 1, "entry key"),
		ValidArgsFunction: completeKeys(a),
		RunE: func(cmd *cobra.Command, args []string) error {
			key := args[0]
			if err := checkKey(key); err != nil {
				return err
			}
			c, _, err := a.client()
			if err != nil {
				return err
			}
			ctx, cancel := a.ctx()
			defer cancel()
			e, err := c.Get(ctx, key)
			if err != nil {
				return apiErr(err, key)
			}
			if meta || a.jsonOut {
				doc := []byte(e.Raw)
				if a.StdoutTTY && outFile == "" {
					doc = prettyJSON(doc)
					if !raw {
						doc = safeText(doc)
					}
				}
				return writeOut(a, outFile, append(bytes.TrimRight(doc, "\n"), '\n'))
			}
			if outFile != "" {
				return writeOut(a, outFile, e.Body)
			}
			body := e.Body
			if a.StdoutTTY {
				if isJSON(e.ContentType) {
					body = prettyJSON(body)
				}
				if !raw {
					body = safeText(body)
				}
				if len(body) > 0 && body[len(body)-1] != '\n' {
					body = append(body, '\n')
				}
			}
			_, err = a.Out.Write(body)
			return err
		},
	}
	cmd.Flags().BoolVar(&meta, "meta", false, "print the metadata envelope as JSON")
	cmd.Flags().BoolVar(&raw, "raw", false, "on a terminal, print the exact bytes, control characters included")
	cmd.Flags().StringVarP(&outFile, "output", "o", "", "write to this file instead of stdout")
	return cmd
}

func writeOut(a *App, path string, data []byte) error {
	if path == "" || path == "-" {
		_, err := a.Out.Write(data)
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func newPutCmd(a *App) *cobra.Command {
	var value, ctype, ifMatch string
	var create, asJSON bool
	cmd := &cobra.Command{
		Use:   "put <key> [file]",
		Short: "Create or replace an entry",
		Long: `Store a body under a key, creating the entry or replacing it.

The body comes from a file, from stdin (pass - or pipe it in), or from --value.
Piped-in stdin that turns out empty is refused, so a forgotten file argument
can't blank an entry; pass - or --value '' to store an empty body.
The content type comes from --type, else the file's extension (.json, .md,
.yaml, .html, .csv), else text/plain. Bodies must be UTF-8, and JSON bodies
must parse; both are checked before sending.

--create only creates: it fails with exit code 5 if the key exists.
--if-match only replaces the version with that ETag, also failing with exit
code 5 if someone changed it since.`,
		Example: `  cyall put prs/42 pr-42.json
  cyall put notes/today --value "Shipped 1.0.3"
  git log -5 --oneline | cyall put notes/recent-commits
  cyall put roadmap roadmap.md --if-match '"812-v3"'
  cyall put locks/deploy --create --value "$(hostname)"`,
		Args:              rangeArgs(1, 2, "entry key"),
		ValidArgsFunction: completeKeys(a),
		RunE: func(cmd *cobra.Command, args []string) error {
			key := args[0]
			if err := checkKey(key); err != nil {
				return err
			}
			if err := checkIfMatch(cmd); err != nil {
				return err
			}
			if create && ifMatch != "" {
				return argsErr(cmd, "--create and --if-match can't be used together")
			}
			if asJSON {
				if ctype != "" && ctype != "application/json" {
					return argsErr(cmd, "--json and --type disagree")
				}
				ctype = "application/json"
			}
			var body []byte
			source := "the body"
			switch {
			case cmd.Flags().Changed("value"):
				if len(args) == 2 {
					return argsErr(cmd, "give a file or --value, not both")
				}
				body = []byte(value)
				source = "--value"
			case len(args) == 2 && args[1] != "-":
				b, err := os.ReadFile(args[1])
				if err != nil {
					return &ExitError{Code: ExitUsage, Msg: err.Error()}
				}
				body, source = b, args[1]
				if ctype == "" {
					ctype = typeForFile(args[1])
				}
			default:
				if len(args) < 2 && a.StdinTTY {
					return argsErr(cmd, "no body: give a file, --value, or pipe it in")
				}
				b, err := io.ReadAll(a.In)
				if err != nil {
					return err
				}
				if len(b) == 0 && len(args) < 2 {
					return argsErr(cmd, "stdin was empty: give a file or --value, or pass - to store an empty body")
				}
				body, source = b, "stdin"
			}
			if ctype == "" {
				ctype = "text/plain"
			}
			if err := checkBody(body, ctype, source); err != nil {
				return err
			}
			c, _, err := a.client()
			if err != nil {
				return err
			}
			ctx, cancel := a.ctx()
			defer cancel()
			m, created, err := c.Put(ctx, key, body, ctype, api.PutOptions{IfMatch: ifMatch, Create: create})
			if err != nil {
				ee := apiErr(err, key)
				var x *ExitError
				if create && errors.As(ee, &x) && x.API != nil && x.API.Status == 412 {
					x.Msg = key + " already exists"
					if x.API.CurrentVersion != nil {
						x.Msg += fmt.Sprintf(" (v%d)", *x.API.CurrentVersion)
					}
				}
				return ee
			}
			if a.jsonOut {
				return writeJSON(a, m)
			}
			if created {
				a.infof("Created %s (v%d)", key, m.Version)
			} else {
				a.infof("Updated %s (v%d → v%d)", key, m.Version-1, m.Version)
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&value, "value", "", "use this text as the body")
	f.StringVarP(&ctype, "type", "t", "", "content type, such as text/markdown")
	f.BoolVar(&asJSON, "json-body", false, "shorthand for --type application/json")
	f.BoolVar(&create, "create", false, "only create; fail if the key exists")
	f.StringVar(&ifMatch, "if-match", "", "only replace the version with this ETag")
	return cmd
}

func newRmCmd(a *App) *cobra.Command {
	var yes bool
	var ifMatch string
	cmd := &cobra.Command{
		Use:     "rm <key>...",
		Aliases: []string{"delete"},
		Short:   "Delete entries",
		Long: `Delete one or more entries. Deleting can't be undone.

On a terminal, rm asks before deleting. Elsewhere (scripts, agents) it needs
-y. --if-match deletes only the version with that ETag (one key only).`,
		Example: `  cyall rm notes/old
  cyall rm -y scratch/a scratch/b
  cyall rm roadmap --if-match '"812-v3"'`,
		Args:              rangeArgs(1, -1, "entry key"),
		ValidArgsFunction: completeKeys(a),
		RunE: func(cmd *cobra.Command, args []string) error {
			for _, k := range args {
				if err := checkKey(k); err != nil {
					return err
				}
			}
			if err := checkIfMatch(cmd); err != nil {
				return err
			}
			if ifMatch != "" && len(args) > 1 {
				return argsErr(cmd, "--if-match works with one key at a time")
			}
			if !yes {
				if !a.Interactive() {
					return argsErr(cmd, "refusing to delete without confirmation: pass -y")
				}
				what := args[0]
				if len(args) > 1 {
					what = fmt.Sprintf("%d entries (%s)", len(args), strings.Join(args, ", "))
				}
				ans, err := a.prompt(fmt.Sprintf("Delete %s? This can't be undone. [y/N]", what), "")
				if err != nil {
					return err
				}
				if !strings.EqualFold(ans, "y") && !strings.EqualFold(ans, "yes") {
					a.infof("Nothing deleted.")
					return nil
				}
			}
			c, _, err := a.client()
			if err != nil {
				return err
			}
			var deleted []string
			for _, k := range args {
				ctx, cancel := a.ctx()
				err := c.Delete(ctx, k, ifMatch)
				cancel()
				if err != nil {
					if a.jsonOut && len(deleted) > 0 {
						_ = writeJSON(a, map[string]any{"deleted": deleted})
					}
					return apiErr(err, k)
				}
				deleted = append(deleted, k)
				a.infof("Deleted %s", k)
			}
			if a.jsonOut {
				return writeJSON(a, map[string]any{"deleted": deleted})
			}
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "don't ask for confirmation")
	cmd.Flags().StringVar(&ifMatch, "if-match", "", "only delete the version with this ETag")
	return cmd
}

func newLsCmd(a *App) *cobra.Command {
	var max int
	cmd := &cobra.Command{
		Use:     "ls [prefix]",
		Aliases: []string{"list"},
		Short:   "List entries",
		Long: `List entries, sorted by key, optionally only those starting with a prefix.

On a terminal, ls prints a table. Piped, it prints one key per line. --json
prints {"entries": [...]} with the API's metadata. All pages are fetched
unless --max caps the count.`,
		Example: `  cyall ls
  cyall ls prs/
  cyall ls notes/ --json
  cyall ls scratch/ | tr '\n' '\0' | xargs -0 cyall rm -y`,
		Args:              rangeArgs(0, 1, ""),
		ValidArgsFunction: completeKeys(a),
		RunE: func(cmd *cobra.Command, args []string) error {
			prefix := ""
			if len(args) == 1 {
				prefix = args[0]
			}
			c, _, err := a.client()
			if err != nil {
				return err
			}
			entries, err := c.ListAll(a.ctx, prefix, max)
			if err != nil {
				return apiErr(err, "")
			}
			if a.jsonOut {
				if entries == nil {
					entries = []api.Meta{}
				}
				return writeJSON(a, map[string]any{"entries": entries})
			}
			if !a.StdoutTTY {
				for _, e := range entries {
					fmt.Fprintln(a.Out, e.Key)
				}
				return nil
			}
			if len(entries) == 0 {
				a.infof("No entries%s.", map[bool]string{true: " under " + prefix, false: ""}[prefix != ""])
				return nil
			}
			tw := tabwriter.NewWriter(a.Out, 0, 0, 2, ' ', 0)
			fmt.Fprintln(tw, "KEY\tTYPE\tSIZE\tVERSION\tUPDATED")
			for _, e := range entries {
				size := ""
				if e.Size != nil {
					size = humanSize(*e.Size)
				}
				fmt.Fprintf(tw, "%s\t%s\t%s\tv%d\t%s\n", safeLine(e.Key), safeLine(e.ContentType), size, e.Version, ago(e.UpdatedAt))
			}
			return tw.Flush()
		},
	}
	cmd.Flags().IntVar(&max, "max", 0, "stop after this many entries (0: no limit)")
	return cmd
}

// completeKeys completes entry keys by listing with the typed prefix.
func completeKeys(a *App) func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	return func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if cmd.Name() != "rm" && len(args) > 0 {
			return nil, cobra.ShellCompDirectiveDefault
		}
		c, _, err := a.client()
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		entries, err := c.ListAll(a.ctx, toComplete, 200)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		out := make([]string, 0, len(entries))
		for _, e := range entries {
			out = append(out, e.Key)
		}
		return out, cobra.ShellCompDirectiveNoFileComp
	}
}

func humanSize(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
}

func ago(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 60*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
	return t.Local().Format("2006-01-02")
}
