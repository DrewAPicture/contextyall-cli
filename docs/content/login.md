# cyall login

Check an API key with the server and save it as a profile. [Add your API key](api-key.md) is the step-by-step version.

<!-- usage login -->

## Examples

```bash
cyall login
cyall login --profile local --host http://localhost:3000
op read "op://Private/cyall/credential" | cyall login --key-stdin --host https://contextyall.dev
```

## Flags

<!-- flags login -->

## Which server it uses

`--host` comes first, then `CYALL_HOST`. If neither is set, `login` asks. It suggests the server of the profile you named with `--profile`, or `https://contextyall.dev`.

With `--key-stdin` there's no question. Pass `--host` or set `CYALL_HOST`, unless `--profile` names a profile that already has a server.

Servers must use `https://`. Plain `http://` works only for your own machine: `localhost`, `127.0.0.1` or `::1`.

## Profile names

The profile is named after the key's project unless you pass `--profile`.

If a profile with that name already points at another server, `login` leaves it alone and asks you to pass `--profile`. Two names that differ only in letter case aren't allowed, because some credential stores ignore case.
