# Scripts and agents

`cyall` behaves predictably without a person at the keyboard: results on stdout, messages on stderr, a fixed set of exit codes, and no surprise prompts.

## Set it up without login

Give a script or a CI job its settings through the environment:

```bash
export CYALL_HOST=https://contextyall.dev
export CYALL_PROJECT=my-app
export CYALL_KEY="$MY_CI_SECRET"

cyall get roadmap
```

Give an agent that only needs to read a read-only key.

## Pipe data in and out

`put` reads stdin, and `get` prints the exact stored bytes when its output is piped:

```bash
git log -5 --oneline | cyall put notes/recent-commits
cyall get config | jq .owner
```

[`upsert`](upsert.md) reads stdin too. It needs `cyall` newer than 0.1.0 and a ContextY'all server newer than 1.2.0. It adds one item to a JSON array, or updates the item with the same `id`, and several jobs can do it at once:

```bash
jq -c '{id, status}' run.json | cyall upsert runs --match id
```

If piped-in stdin turns out to be empty, `put` refuses it, so a failed command upstream can't blank an entry. Pass `-` to store an empty body on purpose.

`ls` prints one key per line when piped:

```bash
cyall ls scratch/ | tr '\n' '\0' | xargs -0 cyall rm -y
```

## JSON output

Add `--json` to get a single JSON document on stdout: either the result, or an error object. A result is on one line when piped, as here, and indented on a terminal. An error is always on one line.

```console
$ cyall ls notes/ --json | cat
{"entries":[{"key":"notes/hello","contentType":"text/plain","version":1,"etag":"\"812-v1\"","createdAt":"2026-01-15T09:30:00Z","updatedAt":"2026-01-15T09:30:00Z","size":16}]}
$ cyall get notes/missing --json 2>/dev/null
{"error":"not_found","exitCode":3,"message":"notes/missing not found (or the key belongs to another project)","status":404}
```

An error object always has `error`, `message` and `exitCode`. It adds `status` when the server answered, and `currentVersion` on a conflict.

Some commands can fail after they've written a result, such as `status`, or `rm` part-way through a list. The result stays the only document on stdout, and the exit code and stderr say what went wrong.

## Prompts

A command never waits for an answer when stdin or stdout isn't a terminal. It fails and names the flag to use instead:

| Command | Flag |
| --- | --- |
| `cyall rm`, `cyall profile rm` | `-y` |
| `cyall login` | `--key-stdin`, with `--host` |

`cyall edit` always needs a terminal. In a script, use `get` and then `put --if-match`.

## Act on the exit code

Exit code 5 means someone else got there first. With `--create`, that's enough to build a lock:

```bash
if cyall put locks/deploy --create --value "$(hostname)"; then
  echo "got the lock"
elif [ $? -eq 5 ]; then
  echo "someone else holds it"
fi
```

[Exit codes](exit-codes.md) lists them all.

## GitHub Actions

To read entries in a workflow without installing `cyall`, use [cyall-actions](https://github.com/DrewAPicture/cyall-actions).
