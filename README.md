# sleeve

Drop a ripped CD into the browser and find it in your music library: identified, tagged, checked, and in the right folder.

sleeve runs next to Jellyfin on a NAS. It takes album folders, single files such as the audio of a video, whole CDs with a cue sheet, and flat piles that a recovery tool brought back without names. Drop the same album again in better quality and it replaces the old copy.

It doesn't guess. Every match rests on the disc layout, the sound, or names and lengths that agree, and you can read which. Whatever isn't certain waits in an inbox with the evidence next to it.

It also doesn't lose music. sleeve compares the decoded audio before and after tagging, sample by sample. Replaced and second copies go to an attic that only you can empty, and every change can be undone.

I built it for my own library. You're welcome to use it, but expect it to fit my setup first.

## Run it

You need Docker, and one mount that holds both the library and sleeve's own folder.

1. Copy [deploy/compose.yaml](deploy/compose.yaml) to the server and create a `data/` folder next to it.
2. Write the `.env` file that its first lines describe.
3. Run `docker compose up -d`, and point Tailscale Serve or another proxy with a login at port 8337.

The [installation guide](docs/guides/install.md) goes through it on a Synology NAS, and the [settings](docs/reference/cli.md#settings) are in the reference.

## What it needs from others

| Service | What sleeve sends | Without it |
| ------- | ----------------- | ---------- |
| [MusicBrainz](https://musicbrainz.org) | Disc layouts, artist and album names | Nothing can be identified |
| [AcoustID](https://acoustid.org) (free key) | Fingerprints of the sound | Files with poor tags wait in the inbox |
| [Cover Art Archive](https://coverartarchive.org) | Release ids | Covers come from your files |

sleeve remembers every answer and keeps to the rate limits.

## Development

The tools come from [mise](https://mise.jdx.dev/), pinned in `.mise.toml`; `ffmpeg` has to be on your `PATH`.

```shell
mise trust && mise install
mise run web:build && mise run build
```

| Task | What it does |
| ---- | ------------ |
| `mise run test` | Run the tests. The engine tests render their own music and cut the power after every rename. |
| `mise run check` | Everything CI checks. Run it before you push. |
| `mise run web:dev` | The web page with invented music, no server needed. |
| `mise run docs-dev` | The documentation website with hot reload. |

[docs/design.md](docs/design.md) explains the decisions, [docs/ui/design.md](docs/ui/design.md) the interface, and [docs/ui/api.md](docs/ui/api.md) the API between the two.

Pull requests are squash-merged with a [Conventional Commit](https://www.conventionalcommits.org/en/v1.0.0/) title, which release-please turns into versions.

## License

[Apache License 2.0](LICENSE)
