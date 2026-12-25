# Avoid overwriting changes

A plain `put` replaces whatever is there. When more than one person or agent writes to the same entry, use a version check so nobody's work is lost.

## Every write has a version

Each write adds 1 to an entry's version and gives it a new ETag, a short label for that exact version. `--meta` shows both:

```console
$ cyall get roadmap --meta
{
  "key": "roadmap",
  "contentType": "text/markdown",
  "version": 3,
  "etag": "\"812-v3\"",
  "createdAt": "2026-01-10T14:02:11Z",
  "updatedAt": "2026-01-15T09:30:00Z",
  "value": "# Roadmap\n"
}
```

## Edit by hand

[`cyall edit`](edit.md) checks for you. If someone saves while your editor is open, nothing is overwritten, and you choose what happens:

- **Merge** opens both versions in your editor, with conflict markers.
- **Save** keeps your copy in a file and leaves theirs in place.
- **Overwrite** replaces theirs with yours.
- **Abort** stops, and tells you where your copy is.

## Update from a script

1. Read the entry's ETag.
2. Make your change.
3. Write it back with `--if-match`.

```bash
set -euo pipefail

etag=$(cyall get roadmap --meta | jq -r .etag)
cyall get roadmap -o roadmap.md
printf '\n- Ship the docs\n' >> roadmap.md
cyall put roadmap roadmap.md --if-match "$etag"
```

Keep the `set -euo pipefail` line: it stops the script if a read fails. Without it, `$etag` could end up empty. `put`, `upsert` and `rm` refuse an empty `--if-match` with exit code 2 and change nothing, but `cyall` 0.1.0 ignores it and overwrites whatever is there.

The ETag includes its double quotes, so keep them when you type one by hand: `--if-match '"812-v3"'`.

If someone changed the entry in between, `put` stores nothing and exits with code 5. Start again from step 1.

## Add to a list

For an entry that holds a JSON array, [`cyall upsert`](upsert.md) adds or updates one item in a single step. Several jobs can do it at the same time without an ETag, and no item is lost. If two of them set the same field of the same item, [the later one wins](upsert.md#several-writers-at-once). It needs `cyall` newer than 0.1.0 and a ContextY'all server newer than 1.2.0.

```bash
cyall upsert deploys deploy.json --match id
```

## Create only once

`--create` writes an entry only if its key doesn't exist yet. If it does, `put` exits with code 5.

```bash
cyall put locks/deploy --create --value "$(hostname)"
```

## Delete safely

`rm` takes `--if-match` too, for one key at a time:

```bash
cyall rm roadmap --if-match '"812-v3"'
```
