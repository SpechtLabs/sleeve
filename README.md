# sleeve

sleeve does one thing, and does it well.

[![CI](https://github.com/SpechtLabs/sleeve/actions/workflows/ci.yaml/badge.svg)](https://github.com/SpechtLabs/sleeve/actions/workflows/ci.yaml)
[![Go Reference](https://pkg.go.dev/badge/github.com/spechtlabs/sleeve.svg)](https://pkg.go.dev/github.com/spechtlabs/sleeve)
[![codecov](https://codecov.io/gh/SpechtLabs/sleeve/graph/badge.svg)](https://codecov.io/gh/SpechtLabs/sleeve)

## Install

```shell
brew install spechtlabs/tap/sleeve
```

Release archives for Linux and macOS are on the [releases page](https://github.com/SpechtLabs/sleeve/releases). The [installation guide](docs/guides/install.md) covers checking their signatures and building from source.

## Usage

```shell
sleeve version
```

`sleeve --help` lists every command, and the [command line reference](docs/reference/cli.md) describes them.

## Development

The tools come from [mise](https://mise.jdx.dev/), pinned in `.mise.toml`:

```shell
mise trust && mise install
```

| Task | What it does |
| ---- | ------------ |
| `mise run build` | Build `bin/sleeve`. |
| `mise run test` | Run the tests with the race detector, writing `coverage.txt`. |
| `mise run lint` | Lint Go with golangci-lint and golint-sl, YAML with yamllint, and the workflows with actionlint. |
| `mise run fmt` | Format go.mod, the Go sources and the Markdown. |
| `mise run check` | Everything CI checks. Run it before you push. |
| `mise run snapshot` | Build every release binary into `dist/` with GoReleaser. |
| `mise run docs-dev` | Serve the documentation website with hot reload. |
| `mise run update-gha` | Pin new GitHub Actions to commit SHAs. |

`pre-commit install` runs the commit-time checks on every commit.

## Contributing

Pull requests are squash-merged, with the pull request title as the commit subject and its description as the body. [release-please](https://github.com/googleapis/release-please) reads them to decide the next version and write the changelog, so the title must be a [Conventional Commit](https://www.conventionalcommits.org/en/v1.0.0/): `feat:` and `fix:` for changes users see, and `chore:`, `ci:`, `build:`, `docs:`, `refactor:` or `test:` for the rest, which don't cut a release.

## License

[Apache License 2.0](LICENSE)
