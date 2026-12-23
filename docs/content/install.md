# Install cyall

Homebrew is the quickest way on macOS and Linux. There's also an install script, a Windows download, and a build from source.

## Homebrew

```bash big
brew install drewapicture/tap/cyall
```

Then add your API key. `cyall` asks for your server first, then the key:

```bash
cyall login
```

[Add your API key](api-key.md) walks through what it asks.

To update later, or remove it:

```bash
brew upgrade cyall
brew uninstall cyall
```

Uninstalling leaves your profiles and saved keys in place. To remove those too, run [`cyall profile rm`](profile.md#rm) for each one first.

## Install script

For macOS and Linux without Homebrew:

```bash
curl -fsSL https://github.com/DrewAPicture/cyall-cli/releases/latest/download/install.sh | sh
```

The script downloads the latest release for your system and checks it against that release's `checksums.txt`. It puts `cyall` in `/usr/local/bin` if you can write there, else in `~/.local/bin`.

| Variable | What it does |
| --- | --- |
| `CYALL_VERSION` | Install this version, such as `0.1.0`, instead of the latest. |
| `CYALL_INSTALL_DIR` | Install into this folder. |

Set them on the `sh` side of the pipe:

```bash
curl -fsSL https://github.com/DrewAPicture/cyall-cli/releases/latest/download/install.sh | CYALL_INSTALL_DIR="$HOME/bin" sh
```

To read the script before running it, download it and run it with `sh install.sh`. Run it again to update.

## Windows

1. Download `cyall_<version>_windows_amd64.zip` from [Releases](https://github.com/DrewAPicture/cyall-cli/releases), or the `arm64` file for an ARM machine.
2. Unzip it.
3. Move `cyall.exe` to a folder on your `PATH`.

Then run `cyall login` in a new terminal.

## From source

With Go 1.26 or later:

```bash
go install github.com/DrewAPicture/cyall-cli/cmd/cyall@latest
```

## Check that it works

```console
$ cyall version
cyall 0.1.0 (commit 624bb5e, built 2026-12-23T09:00:00Z)
```

If your shell can't find `cyall`, the folder it was installed to isn't on your `PATH`. See [Troubleshooting](troubleshooting.md#command-not-found).

## macOS and unsigned builds

Release builds aren't signed or notarized yet. Homebrew clears macOS's quarantine flag for you. If you download an archive by hand and macOS won't open it, clear the flag yourself:

```bash
xattr -d com.apple.quarantine cyall
```
