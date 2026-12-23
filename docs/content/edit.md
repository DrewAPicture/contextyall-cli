# cyall edit

Open an entry in your editor, and save it when you close the editor.

<!-- usage edit -->

## Examples

```bash
cyall edit roadmap
cyall edit notes/new-idea --type text/markdown
EDITOR="code --wait" cyall edit config
```

## Flags

<!-- flags edit -->

## Choose your editor

`edit` uses `$VISUAL`, then `$EDITOR`. If neither is set, it uses Notepad on Windows and `vi` elsewhere.

Some editors hand control back at once instead of waiting for you to close the file. Include their wait flag:

```bash
export EDITOR="code --wait"
```

## What gets saved

- **You made no changes:** nothing is saved.
- **The key doesn't exist yet:** you start from an empty file, and saving creates the entry. If the file is still empty, nothing is created.
- **The body isn't valid,** such as broken JSON: you can edit it again, or stop and keep your copy.
- **Someone else saved first:** nothing is overwritten. You can merge, save your copy, overwrite or stop. See [Avoid overwriting changes](conflicts.md#edit-by-hand).

`edit` needs a terminal. In scripts, use `get` and `put --if-match`.
