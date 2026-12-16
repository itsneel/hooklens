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
