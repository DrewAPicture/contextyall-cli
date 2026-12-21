# cyall

`cyall` is the command-line client for [ContextY'all](https://contextyall.dev), a per-project key/value store for context: PR notes, roadmaps, security test results, conversation summaries, or any other text or JSON.

It runs on macOS, Linux and Windows as a single binary, works the same for people and for agents, and keeps API keys in your OS credential store.

> **Status:** early development. There are no release builds yet; build from source (below).

## Install

From source, with Go 1.26 or later:

```bash
go install github.com/DrewAPicture/contextyall-cli/cmd/cyall@latest
```

Homebrew, an install script and Windows packages will follow with the first release.

## Get started

```bash
cyall login                       # asks for the server and your API key
cyall put notes/hello --value "Hello from cyall"
cyall get notes/hello
cyall ls notes/
cyall edit roadmap                # opens $EDITOR, saves only if nobody changed it meanwhile
cyall rm notes/hello
```

`cyall help`, `cyall help <command>`, `cyall <command> -h` and `cyall <group> help <command>` all show help.

## Commands

| Command | What it does |
| --- | --- |
| `cyall get <key>` | Print an entry. Exact bytes when piped; on a terminal, pretty JSON and escape sequences shown as `^[` (`--raw` turns that off). `--meta` for the metadata envelope, `-o` to write a file. |
| `cyall put <key> [file]` | Create or replace an entry from a file, stdin or `--value`. Content type from `--type` or the file extension. `--create` only creates; `--if-match <etag>` only replaces that version. Empty piped-in stdin is refused unless you pass `-`. |
| `cyall edit <key>` | Edit in your editor. If someone saved first, nothing is overwritten: merge by hand, keep your copy, or overwrite. |
| `cyall rm <key>...` | Delete entries. Asks first on a terminal; needs `-y` in scripts. |
| `cyall ls [prefix]` | List entries, following every page. A table on a terminal, one key per line when piped. |
| `cyall login` | Check a key with the server and save it as a profile. |
| `cyall logout [profile]` | Remove a profile's key from this machine. |
| `cyall profile ls \| show \| use \| rm \| rename` | Manage profiles. `show` prints where each setting comes from. |
| `cyall status` | Check the server and the key in use. |
| `cyall completion bash \| zsh \| fish \| powershell` | Print a shell completion script. Entry keys complete too. |
| `cyall version` | Print the version. |

Global flags: `-p/--profile`, `--host`, `--project`, `--json`, `-q/--quiet`, `--no-color`, `-v/--verbose`, `--timeout` (per request; `0` for no limit).

## Profiles and keys

A profile is a named server, project and API key. `cyall login` asks the server which project a key belongs to, names the profile after it (or `--profile <name>`), and makes it the current profile. If a profile with that name already points at another server, `login` leaves it alone and asks for `--profile`. Profile names that differ only in letter case aren't allowed, since some credential stores ignore case.

- The profile's server and project go in `config.toml`, in `$XDG_CONFIG_HOME/cyall/` if set, else `~/Library/Application Support/cyall/` (macOS), `%AppData%\cyall\` (Windows) or `~/.config/cyall/` (Linux).
- The key goes in the OS credential store: macOS Keychain, Windows Credential Manager, or the Secret Service (GNOME Keyring, KWallet) on Linux. It is never written to a file and never printed in full: `cyall` shows only the key's public id (`cyall_<id>_…`), the same id the server's admin API lists, or the first 12 characters of an older key that has no id.
- On machines without a credential store (containers, CI runners), skip `login` and set `CYALL_HOST`, `CYALL_PROJECT` and `CYALL_KEY`.
- A profile's saved key is only ever sent to that profile's own server. If `--host` or `CYALL_HOST` points somewhere else, set `CYALL_KEY` for that server.
- Servers must use `https://`. Plain `http://` is allowed only for this machine (`localhost`, `127.0.0.1`, `::1`), since every request carries a key.

Each setting comes from the first of these that has it:

1. Flags: `--profile`, `--host`, `--project`.
2. Environment: `CYALL_PROFILE`, `CYALL_HOST`, `CYALL_PROJECT`, `CYALL_KEY`.
3. The nearest `.cyall.toml` in the current folder or above it, up to the top of the repository (profile or project only).
4. The profile's settings and its saved key.
5. The current profile.

### Per-repository `.cyall.toml`

Commit a `.cyall.toml` to a project's repository to make `cyall` use the right profile anywhere inside it:

```toml
profile = "my-app"
```

It may only set `profile` or `project`. It can't hold a key or a server, so a cloned repository can never point `cyall` somewhere you didn't choose.

`cyall` looks in the current folder and its parents, but no higher than the top of the repository (the nearest folder with `.git`) or your home folder. Outside both, only the current folder counts, so a `.cyall.toml` left in a shared folder such as `/tmp` can't change which profile commands below it use. On macOS and Linux, a `.cyall.toml` or `.git` owned by another user, or a `.cyall.toml` anyone can write to, is ignored. A `.cyall.toml` above the repository (one file covering several repositories) no longer applies: put one in each repository.

## Scripts and agents

- Data goes to stdout and messages to stderr. `--json` gives machine-readable output on stdout, always as a single JSON document: the result, or an error object if the command failed before writing one. A command that fails after writing its result (`status`, or `rm` part-way through a list) leaves the result as the only document; the exit code and stderr say what went wrong.
- Nothing prompts without a terminal: a command that would ask fails and names the flag that answers it (`-y`, `--key-stdin`).
- Exit codes:

| Code | Meaning |
| --- | --- |
| 0 | Success |
| 1 | Other error |
| 2 | Bad usage or input (including HTTP 400) |
| 3 | Not found (404) |
| 4 | Not authorised (401, 403, or no key configured) |
| 5 | Conflict (412): changed by someone else, or `--create` on a key that exists |
| 6 | Server or network error (5xx, timeout, DNS, TLS) |
| 7 | Entry too large (413) |

For example, create a lock only if nobody holds it:

```bash
if cyall put locks/deploy --create --value "$(hostname)"; then
  echo "got the lock"
elif [ $? -eq 5 ]; then
  echo "someone else holds it"
fi
```

## Development

```bash
go test ./...
go vet ./...
go build -o cyall ./cmd/cyall
```

Tests run commands in-process against an in-memory fake of the API (`internal/fakeserver`) and a mock credential store.

## License

MIT. See [LICENSE](LICENSE).
