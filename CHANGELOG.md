# Changelog

Notable changes to `cyall`, newest first. Each release adds a section headed `## [x.y.z] - YYYY-MM-DD`; the release workflow checks that the top section matches the version it ships.

## [0.1.0] - 2026-12-23

- First release of `cyall`, the command-line client for the ContextY'all `/v1` API.
- `get`, `put`, `edit`, `rm` and `ls` for entries, with ETag-based conflict checks on `put` and `edit`.
- `login`, `logout`, `profile` and `status`; keys live in the OS credential store, or `CYALL_KEY` on machines without one.
- Per-repository `.cyall.toml` to pick a profile or project.
- Stable exit codes and `--json` output for scripts and agents.
- Install with Homebrew (`brew install drewapicture/tap/cyall`), the install script, a release archive or `go install`.
