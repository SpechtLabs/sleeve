# Web page

sleeve's web page: drop music, watch the count, answer the inbox, take things back.
It's a Next.js app that is exported as static files and embedded into the `sleeve` binary, so the NAS needs no Node server.
The design, with the reasons behind it, is in [docs/ui/design.md](../docs/ui/design.md); the API is in [docs/reference/api.md](../docs/reference/api.md).

## Work on it

| Task                   | What it does                                                             |
| ---------------------- | ------------------------------------------------------------------------ |
| `mise run web:install` | Installs the packages from the lockfile                                  |
| `mise run web:dev`     | Starts the page on `http://127.0.0.1:4200`, with a mock API on port 4201 |
| `mise run web:check`   | Lints, checks the types, runs the tests and builds                       |
| `mise run web:build`   | Exports the page into `out/`, which the next Go build embeds             |

To work against a real sleeve instead of the mock, start one and point the page at it:

```sh
SLEEVE_LIBRARY=/tmp/s/Music SLEEVE_WORK=/tmp/s/.sleeve SLEEVE_DATA=/tmp/s/data \
  mise exec -- go run ./cmd/sleeve serve --offline --listen 127.0.0.1:8399
SLEEVE_API=http://127.0.0.1:8399 mise run web:dev
```

The layout:

- `src/app` holds one small file per address, `src/views` the pages behind them, `src/components` the parts they share.
- `src/lib` holds code without markup: the count, the inbox's grouping and sentences, uploads, formatting, the API client. It has the tests.
- `src/lib/live.tsx` keeps the page current: it reads `/api/state`, listens to `/api/events` and runs the uploads.
- `mock` implements the API with invented music.
- `embed.go`, `handler.go` and `asset.go` serve the export.

Addresses are plain files, so a case or an entry is a query parameter: `/inbox?case=12`, `/inbox?case=pile-3` for the suggestions of drop 3, `/history?entry=40`.

### Other states of the mock

Set a cookie in the browser's console, for example `document.cookie = "mock_scene=empty"`, and reload.

| Cookie                 | Effect                                                         |
| ---------------------- | -------------------------------------------------------------- |
| `mock_scene=empty`     | A sleeve that has never seen a file                            |
| `mock_offline=1`       | The event stream refuses, so the page shows its offline banner |
| `mock_fail=/api/attic` | Paths that start like this answer with 503                     |
| `mock_delay=800`       | Every answer takes this many milliseconds                      |
| `mock_unchecked=3`     | Gaps says it couldn't check three albums                       |

In the mock, a file with `break` in its name fails once while uploading, which shows how an upload resumes. A MusicBrainz link with `ffff` in it isn't found, and one to a `/recording/` answers with a recording.

### Rules for changes

- **No inline styles in the exported HTML.** The Content-Security-Policy allows none, and the build fails if it finds one. A `style` that React sets after loading is fine; the count bar and the spine edges do that.
- **No files from other hosts.** The font comes from `@fontsource-variable/archivo` and is bundled.
- **Orange means "waiting for you", and nothing else.** See the principles in the design.
- **Styles are component classes** in `src/app/globals.css`, on the tokens from the design. Tailwind utilities do the incidental layout.
- **Look at it.** With `mise run web:dev` running, `bun scripts/shots.ts <directory>` saves every screen in light and dark at desktop and phone width. A second argument limits it to names that contain it, such as `inbox` or `phone-dark`. It needs `bun x playwright install chromium` once, or `SHOTS_CHROME` set to a Chromium you already have.
