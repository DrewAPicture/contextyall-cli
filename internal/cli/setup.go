package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/DrewAPicture/cyall-cli/internal/api"
	"github.com/DrewAPicture/cyall-cli/internal/config"
	"github.com/spf13/cobra"
)

// DefaultHost is offered by cyall login.
const DefaultHost = "https://contextyall.dev"

func scopesText(scopes []string) string {
	r, w := false, false
	for _, s := range scopes {
		r = r || s == "entries:read"
		w = w || s == "entries:write"
	}
	switch {
	case r && w:
		return "read and write"
	case r:
		return "read only"
	case w:
		return "write only"
	}
	return "no permissions"
}

const notAKey = "that doesn't look like a ContextY'all API key (it should start with cyall_)"

// askKey asks for an API key without echo. Nothing shows as it's pasted, so
// a paste that didn't take is easy to miss: ask again, twice at most, rather
// than making the user start over.
func (a *App) askKey() (string, error) {
	const tries = 3
	for i := 1; ; i++ {
		fmt.Fprint(a.Err, "API key (input hidden): ")
		k, err := a.ReadSecret()
		if err != nil {
			return "", err
		}
		key := strings.TrimSpace(k)
		if config.ValidKey(key) {
			return key, nil
		}
		problem := notAKey
		if key == "" {
			problem = "no key was entered"
		}
		if i == tries {
			return "", usageErr(problem)
		}
		// Not infof: --quiet must not hide why it's asking again.
		fmt.Fprintf(a.Err, "%s. Paste it again, then press Enter.\n", strings.ToUpper(problem[:1])+problem[1:])
	}
}

func newLoginCmd(a *App) *cobra.Command {
	var keyStdin, noSwitch bool
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Save an API key as a profile",
		Long: `Check an API key with the server and save it as a profile.

login asks for the server and the key. Paste the key and press Enter: it is
read without echo, so nothing shows as you paste. The server
defaults to the host of the profile --profile names, if it exists, else
` + DefaultHost + `; --host or CYALL_HOST answer the question. With
--key-stdin there is no question, so pass --host or set CYALL_HOST unless
--profile names a profile that has a host. The server
says which project the key belongs to, and the profile is named after that
project unless --profile names it. The key is
saved in your OS credential store (macOS Keychain, Windows Credential Manager,
or the Secret Service on Linux); the profile's host and project go in
config.toml. The new profile becomes the current one unless --no-switch.

On a machine with no credential store, such as a container or CI runner,
login can't save a key: set CYALL_HOST, CYALL_PROJECT and CYALL_KEY instead.`,
		Example: `  cyall login
  cyall login --profile local --host http://localhost:3000
  printf %s "$KEY" | cyall login --key-stdin --host https://contextyall.dev`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			f, err := config.Load()
			if err != nil {
				return err
			}
			// The host: --host, else CYALL_HOST, else the host of the profile
			// being replaced, else (after asking, on a terminal) the default.
			// A key is never sent to the default server when the profile it
			// is for points somewhere else.
			host := a.host
			if host == "" {
				host = os.Getenv("CYALL_HOST")
			}
			fallback, fromProfile := DefaultHost, false
			if p, ok := f.Profiles[a.profile]; ok && a.profile != "" && p.Host != "" {
				fallback, fromProfile = p.Host, true
			}
			if host == "" && a.Interactive() && !keyStdin {
				h, err := a.prompt("Server", fallback)
				if err != nil {
					return err
				}
				// The answer shows as it's typed, and a host goes into requests
				// and errors, so catch a key pasted one question early.
				if strings.HasPrefix(strings.ToLower(h), "cyall_") {
					return usageErr("that's an API key, not a server address. It wasn't sent anywhere, but it's on your screen, so clear it. Run cyall login again, press Enter at the Server question to use the address in brackets, then paste the key at the next one")
				}
				host = h
			}
			if host == "" && !fromProfile {
				// Without a prompt, don't guess: the key may be for another server.
				return usageErr("no terminal to ask for the server: pass --host (or set CYALL_HOST), as in --host " + DefaultHost)
			}
			if host == "" {
				host = fallback
			}
			host, err = config.NormalizeHost(host)
			if err != nil {
				return usageErr(err.Error())
			}

			var key string
			switch {
			case keyStdin:
				b, err := io.ReadAll(a.In)
				if err != nil {
					return err
				}
				key = strings.TrimSpace(string(b))
				if key == "" {
					return usageErr("no key came in on stdin: the command or clipboard it was piped from was empty. Run cyall login without --key-stdin to be asked for the key instead")
				}
				if !config.ValidKey(key) {
					return usageErr(notAKey + ". Run cyall login without --key-stdin to be asked for the key instead")
				}
			case a.Interactive():
				if key, err = a.askKey(); err != nil {
					return err
				}
			default:
				return argsErr(cmd, "no terminal to ask for the key: pipe it in with --key-stdin")
			}

			c := a.newClient(host, "", key)
			// --timeout is per request, so each request gets its own deadline,
			// started after any prompt.
			ctx, cancel := a.ctx()
			who, err := c.Whoami(ctx)
			cancel()
			project := a.project
			kind, perms := "", ""
			var ae *api.Error
			switch {
			case err == nil:
				if !config.ValidProjectKey(who.Project) {
					return &ExitError{Code: ExitFailure, Msg: fmt.Sprintf("the server named an invalid project %q for this key; nothing was saved", who.Project)}
				}
				if project != "" && project != who.Project {
					return usageErr(fmt.Sprintf("this key belongs to project %s, not %s", who.Project, project))
				}
				project, kind, perms = who.Project, who.Kind, scopesText(who.Scopes)
			case errors.As(err, &ae) && ae.Status == 404:
				// A server from before /v1/whoami: check the key against the given project.
				if project == "" && a.Interactive() && !keyStdin {
					if project, err = a.prompt("Project key", ""); err != nil {
						return err
					}
				}
				if project == "" {
					return usageErr("this server can't say which project the key is for: pass --project")
				}
				if !config.ValidProjectKey(project) {
					return usageErr(fmt.Sprintf("invalid project key %q", project))
				}
				c.Project = project
				ctx, cancel := a.ctx()
				_, err := c.List(ctx, "", "", 1)
				cancel()
				if err != nil {
					if errors.As(err, &ae) && ae.Status == 404 {
						return &ExitError{Code: ExitAuth, Msg: fmt.Sprintf("this key doesn't belong to project %s", project), API: ae}
					}
					if errors.As(err, &ae) && ae.Status == 403 {
						break // a write-only key can't list, but it is valid for this project
					}
					return apiErr(err, "")
				}
			default:
				return apiErr(err, "")
			}

			name := a.profile
			if name == "" {
				name = project
			}
			if !config.ValidProfileName(name) {
				return usageErr(fmt.Sprintf("invalid profile name %q", name))
			}
			// A profile named after the project may already hold the key for
			// another server. Only replace it when it was named on purpose.
			if p, ok := f.Profiles[name]; ok && a.profile == "" && p.Host != host {
				return usageErr(fmt.Sprintf("profile %s already exists for %s: pass --profile <name> to save this key for %s under another name, or --profile %s to replace it", name, p.Host, host, name))
			}
			// Credential stores on Windows ignore letter case, so a name that
			// differs from another profile's only by case would share its key.
			if other := caseTwin(f, name); other != "" {
				return usageErr(fmt.Sprintf("profile %s already exists: profile names that differ only in letter case aren't allowed", other))
			}
			oldKey, _ := config.GetKey(name)
			if err := config.SetKey(name, key); err != nil {
				return &ExitError{Code: ExitFailure, Msg: fmt.Sprintf("couldn't save the key: %v. Nothing was saved. On machines without a credential store, set CYALL_HOST, CYALL_PROJECT and CYALL_KEY instead", err)}
			}
			_, existed := f.Profiles[name]
			f.Profiles[name] = config.Profile{Host: host, Project: project}
			if !noSwitch || f.Current == "" {
				f.Current = name
			}
			if err := f.Save(); err != nil {
				// Put the old key back, so the profile never pairs the new
				// key with the old host.
				if oldKey != "" {
					_ = config.SetKey(name, oldKey)
				} else {
					_ = config.DeleteKey(name)
				}
				return err
			}
			if a.jsonOut {
				return writeJSON(a, map[string]any{"profile": name, "host": host, "project": project, "kind": kind, "current": f.Current == name})
			}
			desc := ""
			if kind != "" {
				desc = fmt.Sprintf(" (%s key, %s)", kind, perms)
			}
			verb := "Saved"
			if existed {
				verb = "Updated"
			}
			a.infof("Logged in to %s, project %s%s.", host, project, desc)
			a.infof("%s profile %s%s.", verb, name, map[bool]string{true: ", now the current profile", false: ""}[f.Current == name])
			return nil
		},
	}
	cmd.Flags().BoolVar(&keyStdin, "key-stdin", false, "read the key from stdin instead of prompting")
	cmd.Flags().BoolVar(&noSwitch, "no-switch", false, "don't make the new profile the current one")
	return cmd
}

func newLogoutCmd(a *App) *cobra.Command {
	return &cobra.Command{
		Use:   "logout [profile]",
		Short: "Remove a profile's key from the credential store",
		Long: `Remove a profile's API key from the OS credential store. The profile's host
and project stay, so cyall login --profile <name> can add a key again. To
remove the profile too, use cyall profile rm.

Logging out doesn't revoke the key on the server.`,
		Example: `  cyall logout
  cyall logout local`,
		Args:              rangeArgs(0, 1, ""),
		ValidArgsFunction: completeProfiles,
		RunE: func(cmd *cobra.Command, args []string) error {
			f, err := config.Load()
			if err != nil {
				return err
			}
			var name string
			if len(args) == 1 {
				name = args[0]
			} else {
				// The profile other commands would use: --profile, else
				// CYALL_PROFILE, else .cyall.toml, else the current profile.
				r, _, err := a.resolve(false)
				if err != nil {
					return err
				}
				name = r.Profile
			}
			if name == "" {
				return usageErr("no profile in use: name one, as in cyall logout <profile>")
			}
			if _, ok := f.Profiles[name]; !ok {
				return usageErr(fmt.Sprintf("profile %q doesn't exist", name))
			}
			if err := config.DeleteKey(name); err != nil {
				return err
			}
			a.infof("Removed the key for profile %s.", name)
			return nil
		},
	}
}

func completeProfiles(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	f, err := config.Load()
	if err != nil || len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return f.Names(), cobra.ShellCompDirectiveNoFileComp
}

func newProfileCmd(a *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "profile",
		Aliases: []string{"profiles"},
		Short:   "List, show, switch and remove profiles",
		Long: `A profile is a named server, project and API key. cyall login creates them.

Which profile a command uses: --profile, else CYALL_PROFILE, else the nearest
.cyall.toml (in the current folder or above it, up to the top of the
repository), else the current profile.

A profile's saved key is only sent to the profile's own server: with --host
or CYALL_HOST pointing elsewhere, set CYALL_KEY too.`,
		Example: `  cyall profile ls
  cyall profile use local
  cyall profile show`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return cmd.Help() },
	}

	ls := &cobra.Command{
		Use:     "ls",
		Aliases: []string{"list"},
		Short:   "List profiles",
		Example: "  cyall profile ls\n  cyall profile ls --json",
		Args:    noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			f, err := config.Load()
			if err != nil {
				return err
			}
			if a.jsonOut {
				out := []map[string]any{}
				for _, n := range f.Names() {
					p := f.Profiles[n]
					out = append(out, map[string]any{"name": n, "host": p.Host, "project": p.Project, "current": n == f.Current})
				}
				return writeJSON(a, map[string]any{"profiles": out})
			}
			if len(f.Profiles) == 0 {
				a.infof("No profiles yet. Run cyall login to add one.")
				return nil
			}
			tw := tabwriter.NewWriter(a.Out, 0, 0, 2, ' ', 0)
			fmt.Fprintln(tw, "\tPROFILE\tPROJECT\tHOST")
			for _, n := range f.Names() {
				p := f.Profiles[n]
				mark := ""
				if n == f.Current {
					mark = "*"
				}
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", mark, n, p.Project, p.Host)
			}
			return tw.Flush()
		},
	}

	show := &cobra.Command{
		Use:               "show [profile]",
		Short:             "Show the settings a command would use, and where each comes from",
		Example:           "  cyall profile show\n  cyall profile show local",
		Args:              rangeArgs(0, 1, ""),
		ValidArgsFunction: completeProfiles,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				a.profile = args[0]
			}
			r, _, err := a.resolve(true)
			if err != nil {
				return err
			}
			return printResolved(a, r)
		},
	}

	use := &cobra.Command{
		Use:               "use <profile>",
		Aliases:           []string{"switch"},
		Short:             "Make a profile the current one",
		Example:           "  cyall profile use local",
		Args:              rangeArgs(1, 1, "profile name"),
		ValidArgsFunction: completeProfiles,
		RunE: func(cmd *cobra.Command, args []string) error {
			f, err := config.Load()
			if err != nil {
				return err
			}
			if _, ok := f.Profiles[args[0]]; !ok {
				return usageErr(fmt.Sprintf("profile %q doesn't exist; see cyall profile ls", args[0]))
			}
			f.Current = args[0]
			if err := f.Save(); err != nil {
				return err
			}
			a.infof("Now using profile %s.", args[0])
			return nil
		},
	}

	var yes bool
	rm := &cobra.Command{
		Use:               "rm <profile>",
		Aliases:           []string{"remove"},
		Short:             "Remove a profile and its saved key",
		Example:           "  cyall profile rm local\n  cyall profile rm -y old",
		Long:              "Remove a profile and its key from this machine. This doesn't revoke the key on the server.",
		Args:              rangeArgs(1, 1, "profile name"),
		ValidArgsFunction: completeProfiles,
		RunE: func(cmd *cobra.Command, args []string) error {
			f, err := config.Load()
			if err != nil {
				return err
			}
			name := args[0]
			if _, ok := f.Profiles[name]; !ok {
				return usageErr(fmt.Sprintf("profile %q doesn't exist", name))
			}
			if !yes {
				if !a.Interactive() {
					return argsErr(cmd, "refusing to remove a profile without confirmation: pass -y")
				}
				ans, err := a.prompt(fmt.Sprintf("Remove profile %s and its saved key? [y/N]", name), "")
				if err != nil {
					return err
				}
				if !strings.EqualFold(ans, "y") && !strings.EqualFold(ans, "yes") {
					return nil
				}
			}
			if err := config.DeleteKey(name); err != nil {
				return err
			}
			delete(f.Profiles, name)
			if f.Current == name {
				f.Current = ""
			}
			if err := f.Save(); err != nil {
				return err
			}
			a.infof("Removed profile %s.", name)
			return nil
		},
	}
	rm.Flags().BoolVarP(&yes, "yes", "y", false, "don't ask for confirmation")

	rename := &cobra.Command{
		Use:               "rename <old> <new>",
		Short:             "Rename a profile",
		Example:           "  cyall profile rename my-app my-app-live",
		Args:              rangeArgs(2, 2, "old and new profile names"),
		ValidArgsFunction: completeProfiles,
		RunE: func(cmd *cobra.Command, args []string) error {
			old, nu := args[0], args[1]
			f, err := config.Load()
			if err != nil {
				return err
			}
			p, ok := f.Profiles[old]
			if !ok {
				return usageErr(fmt.Sprintf("profile %q doesn't exist", old))
			}
			if _, taken := f.Profiles[nu]; taken {
				return usageErr(fmt.Sprintf("profile %q already exists", nu))
			}
			if other := caseTwin(f, nu); other != "" && other != old {
				return usageErr(fmt.Sprintf("profile %s already exists: profile names that differ only in letter case aren't allowed", other))
			}
			if !config.ValidProfileName(nu) {
				return usageErr(fmt.Sprintf("invalid profile name %q", nu))
			}
			key, err := config.GetKey(old)
			if err != nil {
				return err
			}
			if key != "" {
				if err := config.SetKey(nu, key); err != nil {
					return err
				}
			}
			f.Profiles[nu] = p
			delete(f.Profiles, old)
			if f.Current == old {
				f.Current = nu
			}
			if err := f.Save(); err != nil {
				if key != "" {
					_ = config.DeleteKey(nu) // don't leave the key under a name config.toml doesn't have
				}
				return err
			}
			if key != "" {
				_ = config.DeleteKey(old)
				// On Windows a case-only rename names the same credential, so
				// deleting the old name deleted the new one too: save it again.
				if strings.EqualFold(old, nu) {
					if k, _ := config.GetKey(nu); k == "" {
						if err := config.SetKey(nu, key); err != nil {
							return err
						}
					}
				}
			}
			a.infof("Renamed profile %s to %s.", old, nu)
			return nil
		},
	}

	cmd.AddCommand(ls, show, use, rm, rename)
	return cmd
}

func printResolved(a *App, r *config.Resolved) error {
	keyShown := ""
	if r.Key != "" {
		keyShown = config.KeyPrefix(r.Key)
	}
	if a.jsonOut {
		out := map[string]any{
			"profile": r.Profile, "profileFrom": r.ProfileFrom,
			"host": r.Host, "hostFrom": r.HostFrom,
			"project": r.Project, "projectFrom": r.ProjectFrom,
			"keyPrefix": keyShown, "keyFrom": r.KeyFrom,
		}
		if r.KeyNote != "" {
			out["keyNote"] = r.KeyNote
		}
		if r.RepoFile != nil {
			out["repoFile"] = r.RepoFile.Path
		}
		return writeJSON(a, out)
	}
	tw := tabwriter.NewWriter(a.Out, 0, 0, 2, ' ', 0)
	row := func(label, val, from string) {
		if val == "" {
			val = "(not set)"
		}
		if from != "" {
			from = "from " + from
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", label, val, from)
	}
	row("Profile", r.Profile, r.ProfileFrom)
	row("Host", r.Host, r.HostFrom)
	row("Project", r.Project, r.ProjectFrom)
	row("Key", keyShown, r.KeyFrom)
	if err := tw.Flush(); err != nil {
		return err
	}
	if r.KeyNote != "" {
		fmt.Fprintf(a.Out, "\nNo key: %s.\n", r.KeyNote)
	}
	return nil
}

func newStatusCmd(a *App) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Check the server and the current key",
		Long: `Show which profile, server, project and key commands will use, and where each
setting comes from. Then check the server's health and ask it about the key.
Exits 0 only if the server is healthy and the key works for the project.`,
		Example: `  cyall status
  cyall status -p local
  cyall status --json`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			r, _, err := a.resolve(true)
			if err != nil {
				return err
			}
			result := map[string]any{}
			if !a.jsonOut {
				if err := printResolved(a, r); err != nil {
					return err
				}
			}
			if r.Host == "" {
				return &ExitError{Code: ExitAuth, Msg: "not logged in: run cyall login"}
			}
			c := a.newClient(r.Host, r.Project, r.Key)
			// --timeout is per request, so each request gets its own deadline.
			ctx, cancel := a.ctx()
			start := time.Now()
			health, status, err := c.Health(ctx)
			cancel()
			if err != nil {
				return apiErr(err, "")
			}
			rtt := time.Since(start).Round(time.Millisecond)
			result["server"] = map[string]any{"status": status, "health": health, "roundTripMs": rtt.Milliseconds()}
			var problem error
			serverLine := fmt.Sprintf("ok (%s)", rtt)
			if status != 200 {
				serverLine = fmt.Sprintf("unhealthy (HTTP %d: %v)", status, health)
				problem = &ExitError{Code: ExitServer, Msg: "the server reports a problem"}
			}
			keyLine := ""
			switch {
			case r.Key == "" && r.KeyNote != "":
				keyLine = "no key: " + r.KeyNote
				problem = &ExitError{Code: ExitAuth, Msg: "no API key"}
			case r.Key == "":
				keyLine = "no key: run cyall login, or set CYALL_KEY"
				problem = &ExitError{Code: ExitAuth, Msg: "no API key"}
			default:
				ctx, cancel := a.ctx()
				who, err := c.Whoami(ctx)
				cancel()
				var ae *api.Error
				switch {
				case err == nil:
					result["key"] = who
					keyLine = fmt.Sprintf("%s key for project %s, %s", who.Kind, who.Project, scopesText(who.Scopes))
					if who.Label != "" {
						keyLine += fmt.Sprintf(" (%q)", who.Label)
					}
					if who.ID != "" {
						keyLine += ", key id " + who.ID
					}
					if r.Project != "" && who.Project != r.Project {
						keyLine += fmt.Sprintf("; but the project in use is %s, so entry commands will get 404", r.Project)
						problem = &ExitError{Code: ExitAuth, Msg: "the key is for another project"}
					}
				case errors.As(err, &ae) && ae.Status == 404:
					// A server from before /v1/whoami: check the key against
					// the project, as login does.
					if r.Project == "" {
						keyLine = "unknown (the server is too old for /v1/whoami, and no project is set)"
						problem = &ExitError{Code: ExitUsage, Msg: "no project set: use --project or CYALL_PROJECT, or cyall login"}
						break
					}
					ctx, cancel := a.ctx()
					_, lerr := c.List(ctx, "", "", 1)
					cancel()
					switch {
					case lerr == nil, errors.As(lerr, &ae) && ae.Status == 403:
						// A write-only key can't list, but it is valid for this project.
						keyLine = fmt.Sprintf("works for project %s (the server is too old for /v1/whoami to say more)", r.Project)
					case errors.As(lerr, &ae) && ae.Status == 404:
						keyLine = fmt.Sprintf("this key doesn't belong to project %s", r.Project)
						problem = &ExitError{Code: ExitAuth, Msg: keyLine, API: ae}
					default:
						keyLine = apiErr(lerr, "").Error()
						if problem == nil {
							problem = apiErr(lerr, "")
						}
					}
				default:
					keyLine = apiErr(err, "").Error()
					if problem == nil {
						problem = apiErr(err, "")
					}
				}
			}
			if a.jsonOut {
				if err := writeJSON(a, result); err != nil {
					return err
				}
			} else {
				tw := tabwriter.NewWriter(a.Out, 0, 0, 2, ' ', 0)
				fmt.Fprintf(tw, "Server\t%s\n", safeLine(serverLine))
				fmt.Fprintf(tw, "Access\t%s\n", safeLine(keyLine))
				_ = tw.Flush()
			}
			return problem
		},
	}
}

// caseTwin returns an existing profile whose name differs from name only in
// letter case, or "".
func caseTwin(f *config.File, name string) string {
	for n := range f.Profiles {
		if n != name && strings.EqualFold(n, name) {
			return n
		}
	}
	return ""
}
