# cyall get

Print an entry.

<!-- usage get -->

## Examples

```bash
cyall get prs/42
cyall get prs/42 --meta
cyall get roadmap -o roadmap.md
cyall get config | jq .owner
```

## Flags

<!-- flags get -->

## What it prints

When piped, or written to a file with `-o`, the body is the exact stored bytes.

On a terminal, `get` makes three changes so the body is safe and easy to read:

- JSON is pretty-printed.
- A final newline is added if the body has none.
- Control characters that could take over your terminal are shown as text, such as `^[`.

`--raw` turns off the last one.

`--meta` or `--json` prints a JSON document with the body, version, ETag, content type and timestamps.
