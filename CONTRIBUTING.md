# Contributing to Hooklens

For a bug, include the smallest example that reproduces it. For a feature, describe the webhook workflow you want to support. Check the [open issues](https://github.com/itsneel/hooklens/issues) first. Use [SECURITY.md](SECURITY.md) for suspected vulnerabilities.

## Local setup

Install Go using the version in `go.mod` and GNU Make. From a checkout, run `make run` and open [localhost:8080](http://localhost:8080). Use `make run HOOKLENS_ADDR=127.0.0.1:9090` if port 8080 is busy. Docker is optional.

- `server/` contains the Go HTTP handlers, authentication and tests.
- `ui/` contains the dashboard. The build embeds its assets via `ui/embed.go`. Restart the server after editing assets. When adding an asset, update the embed list and the HTTP routes together.
- `scripts/` contains packaging and remote Docker helpers.

## Before opening a pull request

1. Run `make fmt` and `make ci`. Use `make help` for individual checks.
2. For server changes, add tests that exercise the relevant HTTP behavior. Check that one inbox cannot read or change another.
3. For UI changes, try a test request, switch tabs, and reload in both themes. Check narrow windows as well as desktop. Use synthetic data for screenshots.
4. Update the README for changes to commands, behavior or configuration. Describe the change, how you tested it and any limitations in the PR.

Leave local settings, inbox keys, captured requests and built binaries out of commits. Contributions use the project's [MIT license](LICENSE). Please follow the [code of conduct](CODE_OF_CONDUCT.md).

## Branch protection

Open a pull request from a topic branch. The [owner review ruleset](.github/rulesets/owner-review.json) covers `master` and `release`. It blocks direct pushes, force pushes and branch deletion. All files belong to [@itsneel](.github/CODEOWNERS) for review. New commits dismiss stale approvals.

The owner can bypass review only when merging a pull request, including one they authored. Use squash or rebase. GitHub automatically deletes merged topic branches. Changes to the JSON file alone do not update the live GitHub ruleset.

## Publishing a release

1. Open [Actions → Release](https://github.com/itsneel/hooklens/actions/workflows/release.yml) and choose **Run workflow**. Select the `master` branch and enter a new stable tag such as `v1.2.3`.
2. Review the commit and SHA-256 checksums in the run summary. The package job builds and tests the Linux and macOS binaries for amd64 and arm64.
3. The repository owner selects **Review deployments**, selects **release**, then chooses **Approve and deploy**. Publishing checks that `master` is protected and that GitHub recorded the owner’s approval for this run. It then verifies the files, tags the reviewed commit and creates a GitHub release with generated notes, four binaries, the license and checksums.

The approval gate is configured under **Settings → Environments → release**. Keep the owner as the sole required reviewer, allow self-review for owner-initiated runs, disable administrator bypass and restrict deployment to the `master` branch. These settings live in GitHub and must be configured separately in a new repository.

If publication fails after tagging, check the tag and draft release before retrying. The workflow refuses to overwrite an existing tag.
