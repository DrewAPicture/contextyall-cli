# Profiles

A profile is a saved server, project and API key. Use one for each project you work with, and switch between them by name.

## Add a profile

[`cyall login`](login.md) creates a profile and names it after the key's project. Pass `--profile` to choose the name yourself:

```bash
cyall login --profile staging --host https://staging.example.com
```

The new profile becomes the current one. Add `--no-switch` to stay on the profile you have.

## Switch between profiles

```console
$ cyall profile ls
   PROFILE  PROJECT  HOST
*  my-app   my-app   https://contextyall.dev
   website  website  https://contextyall.dev
$ cyall profile use website
Now using profile website.
```

To use another profile for a single command, pass `-p`:

```bash
cyall get roadmap -p my-app
```

If `CYALL_PROJECT` or a `.cyall.toml` sets a project, that project still wins over the profile's. Add `--project` to override it too.

## Pin a repository to a profile

Commit a `.cyall.toml` file to a repository, and `cyall` uses that profile anywhere inside it:

```toml
profile = "my-app"
```

The file may set only `profile` or `project`. It can't hold a key or a server, so a repository you clone can never send your key somewhere you didn't choose.

### Where cyall looks for it

`cyall` checks the current folder and then each folder above it. It stops at the top of the repository (the nearest folder with `.git`) or at your home folder. Outside both, it checks only the current folder.

On macOS and Linux, `cyall` ignores a `.cyall.toml` or `.git` that belongs to another user (other than root), and a `.cyall.toml` that anyone can write to.

If one folder holds several repositories, put a `.cyall.toml` in each of them. A single file above them has no effect.

## See which profile is in use

[`cyall profile show`](profile.md#show) prints each setting and where it came from:

```console
$ cyall profile show
Profile  my-app                    from /home/me/my-app/.cyall.toml
Host     https://contextyall.dev   from profile my-app
Project  my-app                    from profile my-app
Key      cyall_Ab12Cd34Ef56Gh78_…  from credential store
```

[Configuration](configuration.md#which-setting-wins) lists the full order.

## Keys stay with their server

A profile's saved key is sent only to that profile's own server. If `--host` or `CYALL_HOST` points somewhere else, `cyall` won't send the key; set `CYALL_KEY` for that server.
