# cyall logout

Remove a profile's API key from this machine.

<!-- usage logout -->

## Examples

```bash
cyall logout
cyall logout local
```

## What it keeps

With no name, `logout` uses the profile in use now. The profile's server and project stay, so `cyall login --profile <name>` can add a key again. To remove the profile as well, use [`cyall profile rm`](profile.md#rm).

Logging out doesn't revoke the key on the server.
