# cyall waitlist

Join the waitlist for the ContextY'all beta. You don't need an account or an API key.

<!-- usage waitlist -->

## Examples

```console
$ cyall waitlist
First name: Ada
Last name: Lovelace
Email: ada@example.com
What would you store first? (optional, press Enter to skip): Release notes
You're on the list. We'll email you when your invite is ready.
```

Or give the answers as flags:

```bash
cyall waitlist --first-name Ada --last-name Lovelace --email ada@example.com
```

## Flags

<!-- flags waitlist -->

## Details

- Names can have letters in any script, accents included, with spaces, hyphens, apostrophes and periods. If the server refuses an answer, `cyall` says why and asks for that one again.
- Joining again with the same email address updates your details. The answer is the same either way.
- You join at `https://contextyall.dev`, whatever [profile](profiles.md) you use, unless `--host` or `CYALL_HOST` names another server. No API key is sent.
- Without a terminal to ask on, `--first-name`, `--last-name` and `--email` are required.
- With `--json`, a refused answer's error has `fields`, with a message for each field to fix.

When your invite arrives, [add your API key](api-key.md).
