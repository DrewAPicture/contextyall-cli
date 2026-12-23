# cyall completion

Print a script that adds tab completion to your shell. Commands, flags, profile names and your entry keys all complete.

<!-- usage completion -->

## zsh

With Homebrew's zsh completions set up:

```bash
cyall completion zsh > "$(brew --prefix)/share/zsh/site-functions/_cyall"
```

Or load it from your `~/.zshrc`, after `compinit`:

```bash
source <(cyall completion zsh)
```

## bash

Install the `bash-completion` package, then add this to your `~/.bashrc`:

```bash
source <(cyall completion bash)
```

## fish

```bash
cyall completion fish > ~/.config/fish/completions/cyall.fish
```

## PowerShell

Add this to your PowerShell profile:

```powershell
cyall completion powershell | Out-String | Invoke-Expression
```

Open a new terminal for the change to take effect.
