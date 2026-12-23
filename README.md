# cyall

`cyall` is the command-line client for [ContextY'all](https://contextyall.dev), a per-project key/value store for context: PR notes, roadmaps, security test results, conversation summaries, or any other text or JSON.

It runs on macOS, Linux and Windows as a single binary, works the same for people and for agents, and keeps API keys in your OS credential store.

**[Read the docs](https://drewapicture.github.io/cyall-cli/)** for guides, every command, and troubleshooting.

## Install

With [Homebrew](https://brew.sh), on macOS or Linux:

```bash
brew install drewapicture/tap/cyall
```

There's also an [install script, a Windows download and `go install`](https://drewapicture.github.io/cyall-cli/install).

## Get started

Log in once. `cyall` asks for your server and your API key; paste the key when it asks (nothing shows as you paste):

```bash
cyall login
```

Then read and write entries:

```bash
cyall put notes/hello --value "Hello from cyall"
cyall get notes/hello
cyall ls notes/
```

`cyall help` and `cyall help <command>` work offline.

## Development

```bash
go test ./...
go vet ./...
go build -o cyall ./cmd/cyall
```

Tests run commands in-process against an in-memory fake of the API (`internal/fakeserver`) and a mock credential store.

### Docs site

The site is built from the Markdown in [`docs/content`](docs/content) by a small Go program in [`docs`](docs). Usage lines and flag tables come from the commands themselves, the build fails on a broken link, and a test fails if a command has no page.

```bash
cd docs
go test ./...
go run . -serve :8080    # then open http://localhost:8080
```

Merging to `main` publishes it to GitHub Pages (`.github/workflows/docs.yml`).

## Releasing

Releases go through a release PR from `release/x.y.z` into `main` that adds the version's section to [`CHANGELOG.md`](CHANGELOG.md), with the release notes in its body (`.claude/skills/release/SKILL.md` has the steps). Squash-merging it runs `.github/workflows/release.yml`, which checks the CHANGELOG matches the branch, runs the tests, tags the merge commit `vx.y.z` (Go modules need the `v`), then runs [GoReleaser](https://goreleaser.com) (`.goreleaser.yaml`) to build every target, create the GitHub release with the archives, `checksums.txt` and `install.sh`, and update the cask in the Homebrew tap. Pushing a `vx.y.z` tag on `main` by hand runs the same workflow. Prerelease versions (`x.y.z-rc.1`) publish as prereleases and leave the cask alone. The tap update needs a `HOMEBREW_TAP_TOKEN` repository secret: a fine-grained token with write access to the tap repository's contents.

Check the config locally with `goreleaser check` and `goreleaser release --snapshot --clean`.

## License

MIT. See [LICENSE](LICENSE).
