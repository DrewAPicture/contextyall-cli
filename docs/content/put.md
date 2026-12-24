# cyall put

Create an entry, or replace one that exists.

<!-- usage put -->

## Examples

```bash
cyall put prs/42 pr-42.json
cyall put notes/today --value "Shipped 1.0.3"
git log -5 --oneline | cyall put notes/recent-commits
cyall put locks/deploy --create --value "$(hostname)"
```

## Flags

<!-- flags put -->

## Where the body comes from

Give a file, use `--value`, or pipe the body in. Bodies must be UTF-8 text.

Piped-in stdin that turns out to be empty is refused. To store an empty body, pass `-` as the file or use `--value ''`.

## Content type

The type comes from `--type`, else from the file's extension, else it's `text/plain`.

| Extension | Content type |
| --- | --- |
| `.json` | `application/json` |
| `.md` | `text/markdown` |
| `.yaml`, `.yml` | `application/yaml` |
| `.html`, `.htm` | `text/html` |
| `.csv` | `text/csv` |

A JSON body is checked before it's sent, so a syntax error never reaches the server. A body from stdin or `--value` has no extension: pass `--json-body` for JSON.

## Entry keys

A key can be up to 255 characters long. Use slashes to group entries, as in `prs/42`. These keys are refused:

- one with an empty part, from a leading, trailing or double slash
- one with a `.` or `..` part
- one that ends with a space or contains a control character

## Change part of an entry

`put` replaces the whole body. To add or update one item of a JSON array, use [`cyall upsert`](upsert.md). For any other change, use [`cyall edit`](edit.md), or [read, change and write back](conflicts.md#update-from-a-script).

## Version checks

`--create` and `--if-match` exit with code 5 instead of overwriting. See [Avoid overwriting changes](conflicts.md).
