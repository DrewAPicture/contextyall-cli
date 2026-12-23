# Your project's context, from the command line

`cyall` reads and writes entries in [ContextY'all](https://contextyall.dev): PR notes, roadmaps, test results, conversation summaries, or any other text or JSON. It's a single binary for macOS, Linux and Windows, and it works the same for people, scripts and agents.

## Install it and add your key

Install `cyall` with [Homebrew](https://brew.sh), on macOS or Linux:

```bash big
brew install drewapicture/tap/cyall
```

Then log in. `cyall` asks for your server and your API key, checks the key, and saves it in your system's credential store:

```console
$ cyall login
Server [https://contextyall.dev]: 
API key (input hidden): 
Logged in to https://contextyall.dev, project my-app (agent key, read and write).
Saved profile my-app, now the current profile.
```

Press Enter to accept the server, paste your key, and press Enter again. Nothing shows as you paste, so your key never lands on the screen or in your shell history. [Add your API key](api-key.md) covers where to get a key, password managers, and machines with no one at the keyboard.

Not using Homebrew? There's an [install script](install.md#install-script), a [Windows download](install.md#windows) and [`go install`](install.md#from-source).

## Store something and read it back

Every entry has a key, such as `notes/hello`, and a body of text or JSON.

```console
$ cyall put notes/hello --value "Hello from cyall"
Created notes/hello (v1)
$ cyall get notes/hello
Hello from cyall
$ cyall ls notes/
KEY          TYPE        SIZE  VERSION  UPDATED
notes/hello  text/plain  16 B  v1       just now
```

Use slashes to group entries, then list a group by its prefix. To change an entry in your own editor, run `cyall edit notes/hello`.

## Where to go next

- [Profiles](profiles.md): use several projects or servers, and pin a repository to one of them.
- [Scripts and agents](scripts.md): JSON output, exit codes and CI.
- [Avoid overwriting changes](conflicts.md): make sure two writers never lose each other's work.
- [Commands](get.md): every command, with its flags and examples.
