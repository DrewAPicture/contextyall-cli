# cyall ls

List entries, sorted by key.

<!-- usage ls -->

## Examples

```bash
cyall ls
cyall ls prs/
cyall ls notes/ --json
```

## Flags

<!-- flags ls -->

## What it prints

On a terminal, a table:

```console
$ cyall ls notes/
KEY          TYPE           SIZE    VERSION  UPDATED
notes/hello  text/plain     16 B    v1       just now
notes/today  text/markdown  1.2 KB  v4       3h ago
```

When piped, one key per line. With `--json`, an `entries` list with each entry's metadata, but not its body.

`ls` fetches every page of results. Use `--max` to stop early.
