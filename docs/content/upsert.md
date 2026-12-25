# cyall upsert

Add one item to an entry that holds a JSON array, or update the item that's already there.

<!-- usage upsert -->

`upsert` needs a version of `cyall` newer than 0.1.0 and a ContextY'all server newer than 1.2.0.

## Examples

```bash
cyall upsert contacts --match email --value '{"email":"ada@example.com","name":"Ada"}'
cyall upsert deploys deploy.json --match id
jq -c '{id, status}' run.json | cyall upsert runs --match id
```

## Flags

<!-- flags upsert -->

## How an item is matched

The item is a JSON object. `--match` names the field that identifies it, and the item must have that field, as a non-empty string or a whole number. Send numeric ids of 16 digits or more as strings.

- **An item in the array has the same value there:** it gets the fields you send, and keeps its others. If several items have that value, only the first one changes.
- **No item does:** yours is added at the end.
- **The entry doesn't exist:** it's created, holding just your item.

Values are compared exactly. `Ada@example.com` and `ada@example.com` are different items, so put values such as email addresses in one form first.

```console
$ cyall upsert contacts --match email --value '{"email":"ada@example.com","name":"Ada"}'
Created contacts with 1 item (v1)
$ cyall upsert contacts --match email --value '{"email":"ada@example.com","team":"docs"}'
Updated an item in contacts (v1 → v2)
$ cyall get contacts | cat
[{"email":"ada@example.com","name":"Ada","team":"docs"}]
```

## Fields for new items only

`--on-insert` takes a second JSON object, stored only when the item is new. Use it for values a later upsert shouldn't change, such as the date something was added:

```bash
cyall upsert contacts ada.json --match email --on-insert '{"added":"2026-01-15"}'
```

If a field is in both, the item's own value is used.

## Several writers at once

The server applies upserts one at a time, so two that add different items, or set different fields of one item, are both kept. If two set the same field of the same item, the one applied last wins.

Sending the same upsert again doesn't add a second item. But if someone changed one of its fields in between, a retry puts your older value back.

Use `--if-match` when the change should only apply to a version you've read. If the entry has changed since, `upsert` exits with code 5. See [Avoid overwriting changes](conflicts.md).

## JSON output

With `--json`, `upsert` prints the entry's metadata and `inserted`, which is `true` when the item was new:

```console
$ cyall upsert contacts ada.json --match email --json | cat
{"key":"contacts","contentType":"application/json","version":3,"etag":"\"812-v3\"","createdAt":"2026-01-15T09:30:00Z","updatedAt":"2026-01-15T09:42:00Z","inserted":false}
```

## When it's refused

An entry that isn't a JSON array is left alone, and `upsert` exits with code 1. That includes a list stored as text: `cyall put` needs `--json-body` to store JSON from `--value` or stdin. If the array would go over the server's size limit, nothing is stored and the exit code is 7.

A key with only write access is enough, since `upsert` never reads the array back. That key can still find out whether a value is in the array, because `upsert` says whether the item was new. If a public form runs it, don't show visitors its output.
