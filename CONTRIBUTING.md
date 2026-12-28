# Contributing to sleeve

Bug reports are the best contribution, above all about a wrong match. Please add the evidence that History shows for the album, and what it really is.

## Set up

The tools come from [mise](https://mise.jdx.dev/), pinned in `.mise.toml`. `ffmpeg` has to be on your `PATH`.

```shell
mise trust && mise install
mise run web:build && mise run build
```

Run it with folders of its own:

```shell
SLEEVE_LIBRARY=/tmp/s/Music SLEEVE_WORK=/tmp/s/.sleeve SLEEVE_DATA=/tmp/s/data ./bin/sleeve serve
```

## Tasks

| Task | What it does |
| ---- | ------------ |
| `mise run test` | Runs the Go tests. They make their own music and cut the power after every rename |
| `mise run check` | Every gate for the Go code |
| `mise run web:check` | Lints, type checks, tests and builds the web page |
| `mise run web:dev` | The web page with invented music, no server needed |
| `mise run docs-dev` | The documentation with hot reload |
| `./deploy/smoke-test.sh IMAGE` | Starts an image and drops a song on it |

## Where things are

| Path | Holds |
| ---- | ----- |
| `internal/match` | Finding out what files are, and how sure that is |
| `internal/engine` | Drops, the library, the attic, questions, undo |
| `internal/audio`, `internal/tags` | Decoding, fingerprints and tags |
| `internal/server` | The HTTP API |
| `web/` | The web page, see [its README](web/README.md) |
| `docs/` | The documentation, sorted by [Diátaxis](https://diataxis.fr): tutorial, guides, reference, understanding |

## Three rules

- A wrong match is worse than a question. If a change makes sleeve accept more, show why it can't be wrong.
- Nothing deletes music except the button in the attic.
- No real music, file names or fingerprints in the repository. Tests make their own.

## Pull requests

They're squash-merged, and the title becomes the commit. It follows [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/), from which release-please makes versions and the changelog.

Renovate keeps the dependencies current and merges its own pull requests once **CI passed** is green. Major versions wait for approval on the dependency dashboard.
