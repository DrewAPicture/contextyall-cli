# Add your API key

Run `cyall login` and paste your key when it asks. You do this once for each project, and every later command finds the key on its own.

## Get a key

Each API key belongs to one project. The person who runs your ContextY'all server creates keys and decides whether each one can read, write or both. A key starts with `cyall_` and is shown in full only when it's created, so keep a copy in your password manager.

No account yet? [Join the beta waitlist](waitlist.md) with `cyall waitlist`.

## Log in

```console
$ cyall login
Server [https://contextyall.dev]: 
API key (input hidden): 
Logged in to https://contextyall.dev, project my-app (agent key, read and write).
Saved profile my-app, now the current profile.
```

1. **Server.** Press Enter to use the address in brackets, or type your own server's address.
2. **API key.** Paste it and press Enter. Nothing shows as you paste. That's on purpose: it keeps your key off the screen and out of your shell history.

`cyall` then asks the server which project the key belongs to and saves it as a [profile](profiles.md) named after that project. If the key is wrong, nothing is saved.

To check the result at any time, run [`cyall status`](status.md).

## Where your key is kept

The key goes in your system's credential store, never in a file:

| System | Credential store |
| --- | --- |
| macOS | Keychain |
| Windows | Credential Manager |
| Linux | Secret Service (GNOME Keyring or KWallet) |

`cyall` never prints a key in full. Where it needs to name one, it shows only the key's public id, such as `cyall_Ab12Cd34Ef56Gh78_…`. An older key has no public id, so `cyall` shows its first 12 characters instead. Six of those are part of the secret, so leave them out of anything you post in public.

## Use a password manager

`--key-stdin` reads the key from another command instead of asking. With the 1Password CLI, for example:

```bash
op read "op://Private/cyall/credential" | cyall login --key-stdin --host https://contextyall.dev
```

There's no question to answer in this form, so name the server with `--host`.

> [!NOTE]
> Don't type a key straight into a command, as in `echo cyall_… | cyall login --key-stdin`. Your shell would save it in its history.

## Machines with no credential store

Containers and CI runners usually have nowhere safe to save a key. Skip `login` there and set three environment variables from your CI's secrets:

```bash
export CYALL_HOST=https://contextyall.dev
export CYALL_PROJECT=my-app
export CYALL_KEY="$MY_CI_SECRET"
```

[Scripts and agents](scripts.md) has more on running without a terminal.

## Replace or remove a key

To replace a key, log in again with the profile's name, and paste the new key when it asks:

```bash
cyall login --profile my-app
```

[`cyall profile ls`](profile.md#ls) lists the names. Without `--profile`, `login` saves the key under its project's name, so a profile you named yourself would keep the old key.

This also makes that profile the current one. Add `--no-switch` to stay on the one you have.

To remove a key from this machine, run [`cyall logout`](logout.md). This doesn't revoke the key on the server; ask the person who runs it to do that.
