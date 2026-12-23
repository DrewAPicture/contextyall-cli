---
name: review-loop
description: Run a cyall-cli PR through the review loop (this repo only). Each round uses the code-review skill, then fixes important findings, and rounds repeat until one comes back clean. Then merge. Use on every PR into main, and when asked to "run it through the review loop" or to review, fix and merge a cyall-cli PR.
---

# The review loop

Adapted from the review loop in Drew's other projects. `AGENTS.md` makes this loop the default for every PR into `main`, so opening a PR, or Drew saying "run it through the review loop", also approves the merge at the end. Nothing else needs asking, except the items under "Stop and ask Drew".

Release PRs (`release/x.y.z` branches in this repository, made by the `release` skill) are out of scope: they only add a CHANGELOG section, and merging one ships a release, so only merge one when Drew means to ship. A PR from a fork, or one that changes anything besides `CHANGELOG.md`, isn't a release PR whatever its branch is called: it goes through the loop, and the release workflow ignores fork branches.

## Steps

1. **Start from a working PR.** CI (`.github/workflows/ci.yml`) runs `go vet` and the tests on Linux, macOS and Windows, gofmt and a build of every release target on Linux, plus `goreleaser check` and `shellcheck install.sh`. It must be green on the head before merging. Run the checks below by hand too, before pushing:
   - `gofmt -l .` (must print nothing), `go vet ./...`, `go test ./...`.
   - `gofmt -l .`, `go vet ./...` and `go test ./...` in `docs/` too when the change touches it or a command's flags or help.
   - `GOOS=windows go vet ./...` and `GOOS=darwin go vet ./...` when the change touches files with build tags or OS-specific code (`internal/config/owner_*.go`, paths, terminals, the credential store).
   - `goreleaser check` if `.goreleaser.yaml` changed, and `goreleaser release --snapshot --clean` if the build, archive or cask settings changed. Delete `dist/` afterwards.
   - `shellcheck install.sh` if it changed. Test it against the snapshot's archives by swapping `fetch` for a local copy: a latest install, a pinned `CYALL_VERSION`, a tampered checksum (must refuse) and a cut-off download (`head -c 1500 install.sh | sh` must run nothing).
   - `actionlint` (with shellcheck) if anything under `.github/workflows/` changed.
   - If a command's behaviour changed, build it (`go build -o /tmp/cyall ./cmd/cyall`) and run it against a local ContextY'all server with a disposable database, or say why you couldn't. The fake server in `internal/fakeserver/` is not a substitute for one real run.
   - Say which checks couldn't run instead of skipping silently.
2. **Each round runs in a subagent.** Give it the PR number, the branch, what the PR does and these rules. It runs `git fetch origin main` and then the `code-review` skill at level `high` on the diff against `origin/main` (`git diff origin/main...HEAD`), never a possibly stale local `main`.
3. **The same subagent fixes every `important` finding.** (`code-review` rates findings `important`, `nit` or `pre_existing`.) It checks that each one is real, fixes it, adds or updates a test where one fits, re-runs the checks from step 1 on what it touched, then commits and pushes to the PR branch. It reports the findings and the fixes, lists the `nit` findings without fixing them, lists every `pre_existing` finding (not fixed in this PR, but carried into the final report so Drew can decide), and gives the pushed SHA, or says nothing changed.
4. **Start a new round on the new head.** The loop ends when a round on the final commit finds nothing `important` and, for security-sensitive PRs, the step 5 pass has already run with no fixes pending. A round that pushed fixes never counts as the clean round.
5. **Security-sensitive PRs also get one `security-review` pass.** That means PRs touching how keys are read, stored, sent or shown (`internal/config/resolve.go`, the credential store, `KeyPrefix`, `CYALL_KEY`, `login`), which host a key goes to, TLS or redirects (`internal/api/`, `NormalizeHost`), the `.cyall.toml` search and its trust checks, printing server text to a terminal (`safeText`, `safeLine`), `install.sh`, or the release workflow and its secrets (`.github/workflows/release.yml`, `.goreleaser.yaml`). Run it before the final clean round, not after it. Real findings from it get fixed the same way, and any fix it pushes starts a new `code-review` round on the new head: no commit merges without a clean round on it. If a later fix touches any of these paths, the `security-review` pass runs again on the new head before the final clean round.
6. **Stop after 8 rounds.** If round 8 still finds important issues, stop and ask Drew, with the open findings.
7. **Bring the final head up to date.** Run `git fetch origin main`, then check whether `origin/main` has moved. If it has, merge it into the branch with `git merge --no-ff origin/main`, resolve any conflicts and re-run the step 1 checks. Never rebase or force-push. A merge of `main` always gets another review round on the merged head, and the `security-review` pass runs again first if the merge touched a step 5 path. Repeat until a clean round lands on a head that's up to date with `origin/main`.
8. **Squash-merge the PR into `main`** once CI is green on the final head (`gh api -X PUT repos/DrewAPicture/cyall-cli/pulls/<N>/merge -f merge_method=squash -f sha=<head>`). If GitHub refuses the merge, stop and ask Drew. Never bypass branch protection without Drew's explicit OK. Then tell Drew the number of rounds, the important fixes in plain words, and any nits left open.

## Stop and ask Drew

- **CI is red on `main`.** If the CI run for a merge you made fails, tell Drew with the run link and don't merge more PRs on top of it until Drew answers.
- **Round 8 still has important findings** (step 6), or **GitHub refuses the merge** (step 8).
- **A security finding whose fix is a judgement call.** Fix it yourself only when the fix is clearly right.
- **The CLI's interface.** Exit codes, `--json` output, flag names, environment variables and config file formats are what scripts and agents depend on (see `internal/cli/exit.go` and `docs/content/`). A fix that changes one of them, or changes which host, project or key a command uses, goes to Drew instead of being decided in the loop. Additive changes are fine.
- **Anything that would weaken a rule in `AGENTS.md`**: printing more of a key, storing a key outside the credential store, prompting without a terminal, plain `http://` to a non-local host.
- **Changes to the review or release rules themselves.** A PR that edits `AGENTS.md`, `CLAUDE.md` or anything under `.claude/` needs Drew's explicit OK before merging.
- **Release and CI config.** Edits to `.goreleaser.yaml`, `install.sh` or any workflow under `.github/workflows/` need Drew's explicit OK before merging, even mid-loop, unless the PR exists to change them and Drew asked for it.
- **Tags and releases.** Never push a tag or create a release as part of the loop.
- **Anything specific to one person's setup or account.** This repo is public; keep that out and ask if a fix seems to need it.

## Reporting

- **Progress:** keep the thread checklist current with the round count and the important fixes so far, for example "Review loop on PR #5 (round 3 running, 4 important fixes so far)".
- **After the merge:** check the CI run for the merge commit if you can, and report it. Say that the change ships with the next release.
