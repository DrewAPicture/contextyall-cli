# cyall rm

Delete one or more entries. This can't be undone.

<!-- usage rm -->

## Examples

```bash
cyall rm notes/old
cyall rm -y scratch/a scratch/b
cyall rm roadmap --if-match '"812-v3"'
```

## Flags

<!-- flags rm -->

## Confirmation

On a terminal, `rm` asks before it deletes. In scripts, pass `-y`; without it, `rm` refuses.

If one delete in a list fails, `rm` stops there. Entries it already deleted stay deleted, and with `--json` they're listed under `deleted`.
