---
name: release
description: Cut a cyall release. Adds the version's CHANGELOG section on a release branch off main and opens the release PR into main; merging it tags, builds and publishes (GitHub release, Homebrew cask, install script). Use when asked to cut, start or ship a release.
argument-hint: "[patch|minor|major]"
---

# Cut a release

A release is a PR from `release/x.y.z` into `main` that only adds the version's section to `CHANGELOG.md`, with the release notes in its body. Go has no version file: release builds get their version from the tag. Squash-merging the PR is what ships it. `.github/workflows/release.yml` then:

1. checks that the branch names an `x.y.z` version (or `x.y.z-rc.N`) and that the top section of `CHANGELOG.md` at the merge commit says the same,
2. runs `go vet` and the tests in a separate job without secrets, then tags the merge commit `vx.y.z` (Go modules need the `v`), and
3. runs GoReleaser, which builds every target, creates the GitHub release `vx.y.z` with the notes between the markers in the PR body, and, for a stable version, updates the cask in the Homebrew tap. A prerelease version (`1.3.0-rc.1`) is published as a prerelease and leaves the cask and `releases/latest` alone.

The latest `vx.y.z` tag is the current release. Always compute the new version from it. Before the first release there are no tags; the first release is `0.1.0` unless the user picks another.

Only merge the release PR when the user means to ship. "Cut a release" means open the PR and stop. "Ship it", "cut a release and merge it" and the like mean merge it too. Release PRs don't go through a review round: they change nothing but `CHANGELOG.md`.

## Steps

1. **Fetch** `main` and the tags, and find the current release:

   ```bash
   git fetch origin main --tags
   last="$(git tag -l 'v[0-9]*.[0-9]*.[0-9]*' --sort=-v:refname | grep -v -- - | head -1)"
   ```

2. **List what's new since `$last`.** Every change lands on `main` as a squash-merged PR, so each commit subject ends in `(#N)`:

   ```bash
   git log --oneline "$last..origin/main"
   ```

   With no tags yet, list all of `main`: `git log --oneline origin/main`. If nothing is new, say so and stop.

3. **Pick the bump.** Use the argument if it's `patch`, `minor` or `major`. Otherwise ask the user, recommending one from the list: `patch` for fixes only, `minor` for new commands, flags or behaviour, `major` only when they ask for it. Before 1.0.0, breaking changes to exit codes or `--json` output are a `minor` bump and must be called out. Compute the new version from `$last` by semver.

4. **Branch off `main` and add the CHANGELOG section** under the intro, above any older sections:

   ```markdown
   ## [<new-version>] - <YYYY-MM-DD>

   - <one line per user-facing change, in plain words>
   ```

   ```bash
   git checkout -b "release/<new-version>" origin/main
   git add CHANGELOG.md
   git commit -m "Release <new-version>"
   git push -u origin "release/<new-version>"
   ```

   No attribution trailers in the commit.

5. **Write the release notes.** The GitHub release shows exactly what's between the markers in the PR body. GitHub's generated notes are a fine starting point (`gh api -X POST repos/DrewAPicture/cyall-cli/releases/generate-notes -f tag_name=v<new-version> -f target_commitish=release/<new-version> -f previous_tag_name=$last --jq .body`; leave out `previous_tag_name` for the first release), but check them against step 2's list. The shape:

   ```markdown
   ## What's Changed
   * <PR title> by @<author> in https://github.com/DrewAPicture/cyall-cli/pull/<N>

   **Full Changelog**: https://github.com/DrewAPicture/cyall-cli/compare/<last>...v<new-version> (first release: https://github.com/DrewAPicture/cyall-cli/commits/v<new-version>)

   ## Upgrade notes
   * <anything users or scripts need to know>
   ```

   Add "Upgrade notes" for a change to exit codes, `--json` output, config files, flags that were renamed or removed, or the minimum server version. Leave the section out when there's nothing.

   The repo is public. Keep account details, host names other than the public default server, and anything about anyone's setup out of the notes.

6. **Open the PR into `main`** with `gh api` (it works in cloud sessions, where `gh pr create` doesn't). Title it `v<new-version> Release`. Its body is a line on what merging does, then the notes between the markers, each marker on its own line:

   ```markdown
   Adds the `<new-version>` CHANGELOG section. Merging this tags `v<new-version>` and publishes release `v<new-version>` with the notes below, the Homebrew cask and the install script.

   <!-- release-notes:start -->
   <notes from step 5>
   <!-- release-notes:end -->
   ```

   ```bash
   gh api repos/DrewAPicture/cyall-cli/pulls \
     -f title="v<new-version> Release" -f head="release/<new-version>" -f base=main \
     -F body=@body.md --jq .html_url
   ```

   Then assign it to `DrewAPicture` (`gh api -X POST repos/DrewAPicture/cyall-cli/issues/<N>/assignees -f "assignees[]=DrewAPicture"`). Report the link. Stop here unless the user asked to ship.

7. **Before merging, check `main` hasn't moved** since you branched (`git fetch origin main && git log --oneline release/<new-version>..origin/main`). A squash merge would ship those commits too, so if there are any, merge `origin/main` into the release branch (`git merge --no-ff origin/main`), add them to the CHANGELOG section and the notes, and push.

8. **Squash-merge it** (`gh api -X PUT repos/DrewAPicture/cyall-cli/pulls/<N>/merge -f merge_method=squash`). Never bypass branch protection; if GitHub refuses, ask the user.

9. **Check that it shipped.** Find the run with `gh api "repos/DrewAPicture/cyall-cli/actions/runs?per_page=5" --jq '.workflow_runs[] | [.name, .event, .head_branch, .status, .conclusion, .html_url] | @tsv'`. Every closed PR starts a "Release" run that's skipped; the one to look at has the release branch as its `head_branch` and should succeed. Report the release link (`https://github.com/DrewAPicture/cyall-cli/releases/tag/v<new-version>`) and the install line (`brew install drewapicture/tap/cyall`).

## If something goes wrong

- **Failed before tagging** (a CHANGELOG mismatch, a failing test): nothing was published. Fix it with a follow-up PR into `main`; if the release PR's version was wrong, ask the user how to proceed. Then push the tag by hand (`git tag v<new-version> <commit on main> && git push origin v<new-version>`) only if the user asks; a tag push runs the same workflow and GoReleaser writes the notes from the commits.
- **Failed after tagging** (GoReleaser, the tap push): re-run the whole run (`gh api -X POST repos/DrewAPicture/cyall-cli/actions/runs/<run_id>/rerun`). The tag step accepts an existing tag on the same commit. If GoReleaser had already created the release, delete that release in the GitHub UI first (the user has to; cloud sessions can't), or the re-run fails on it.
- **The tap push was refused:** the `HOMEBREW_TAP_TOKEN` secret is missing, expired or lacks Contents write on the tap. The user replaces it, then re-runs.
- Don't create tags or releases from a cloud session except as above; the proxy refuses releases.
