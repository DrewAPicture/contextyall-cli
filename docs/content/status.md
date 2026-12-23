# cyall status

Check the server and the API key in use. Start here when something isn't working.

<!-- usage status -->

## Examples

```bash
cyall status
cyall status -p local
cyall status --json
```

## What it prints

```console
$ cyall status
Profile  my-app                    from current profile
Host     https://contextyall.dev   from profile my-app
Project  my-app                    from profile my-app
Key      cyall_Ab12Cd34Ef56Gh78_…  from credential store
Server  ok (84ms)
Access  agent key for project my-app, read and write, key id Ab12Cd34Ef56Gh78
```

The first four lines are the settings your commands will use, and where each comes from. `Server` is the server's health, and `Access` is what your key can do.

`status` exits with 0 only if the server is healthy and the key works for the project.
