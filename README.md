<div align="center">

<img src="docs/.vuepress/public/images/sleeve.svg" width="150" alt="">

# sleeve

**Drop a ripped CD into the browser. Find it in your music library.**

Identified, tagged, checked and in the right folder, ready for Jellyfin.

[Your first album](docs/getting-started/quick-start.md) · [Install it](docs/guides/install-synology.md) · [Documentation](docs/README.md)

</div>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/.vuepress/public/images/inbox-dark.png">
  <img src="docs/.vuepress/public/images/inbox-light.png" alt="sleeve asks which of three editions an album is, and marks where they differ from the dropped files">
</picture>

Ripping a CD takes ten minutes. Naming the files, finding the cover, picking the edition and copying it all to the right place takes longer, and it's no fun. sleeve does that part. You drop the folder and walk away.

It takes what you have: album folders, a single song, a whole CD with a cue sheet, the audio of a video, or thousands of nameless files that a recovery tool brought back.

## What makes it different

**It doesn't guess.** An album goes in when the disc layout, the sound, or names and lengths prove what it is. Everything else waits in an inbox, with the evidence next to it. On an archive of 2,103 files I had already sorted, sleeve agreed on 2,101, asked about two, and got none wrong.

**It doesn't touch the audio.** Tags go into a copy. Then sleeve decodes both files and compares them, sample by sample.

**It keeps the better copy.** Drop the FLAC of an album you have as MP3, and the whole album changes places. The MP3s move to the attic.

**It can take everything back.** Every import, replacement and answer has an undo. Nothing is deleted until you empty the attic yourself, and a power cut in the middle of a move leaves nothing half done.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/.vuepress/public/images/evidence-dark.png">
  <img src="docs/.vuepress/public/images/evidence-light.png" alt="An album in the history, with the reasons for the match and a button to undo it">
</picture>

## Try it

You need Docker and one album.

```bash
mkdir -p ~/sleeve-try/media ~/sleeve-try/data && cd ~/sleeve-try
docker run --rm --user "$(id -u):$(id -g)" -p 127.0.0.1:8337:8337 \
  -v "$PWD/media:/media" -v "$PWD/data:/data" ghcr.io/spechtlabs/sleeve:latest
```

Open <http://localhost:8337> and drop the album on the page. It ends up in `~/sleeve-try/media/Music`, and your own files stay where they are. [The tutorial](docs/getting-started/quick-start.md) goes on from here.

## Run it next to Jellyfin

One container, one mount, no other services. The [compose file](deploy/compose.yaml) runs it as the owner of your music, read-only and without privileges.

| Step | Guide |
| ---- | ----- |
| Install | [Synology NAS](docs/guides/install-synology.md) or [any Linux server](docs/guides/install-linux.md) |
| Open it to yourself, and nobody else | [Tailscale or another proxy](docs/guides/access.md) |
| New albums show up without a scan | [Connect Jellyfin](docs/guides/jellyfin.md) |
| Playlists survive new names | [Connect Navidrome](docs/guides/navidrome.md) |
| Similar songs for new music too | [Connect AudioMuse-AI](docs/guides/audiomuse.md) |
| Bring the music you already have | [Start with an existing library](docs/guides/existing-library.md) |

## Documentation

| | |
| --- | --- |
| **Learn** | [Your first album](docs/getting-started/quick-start.md) |
| **Do** | [Add music](docs/guides/add-music.md) · [Answer questions](docs/guides/answer-questions.md) · [Make rules](docs/guides/rules.md) · [Undo](docs/guides/undo.md) · [Complete albums](docs/guides/gaps.md) · [Tidy up your library](docs/guides/library.md) · [Back up](docs/guides/backup.md) · [Update](docs/guides/update.md) · [Troubleshooting](docs/guides/troubleshooting.md) |
| **Look up** | [Settings](docs/reference/settings.md) · [Commands](docs/reference/commands.md) · [Files, names and tags](docs/reference/files.md) · [Questions and keys](docs/reference/questions.md) · [HTTP API](docs/reference/api.md) |
| **Understand** | [How it decides](docs/understanding/how-it-decides.md) · [Which copy wins](docs/understanding/quality.md) · [Why nothing gets lost](docs/understanding/safety.md) · [What leaves your network](docs/understanding/privacy.md) · [Decisions](docs/understanding/design.md) |

## Is it for you?

I built sleeve for my own library and my own NAS. It's young, and it fits my setup first. You're welcome to use it; keep a backup of your music, as you should anyway.

It leans on [MusicBrainz](https://musicbrainz.org), [AcoustID](https://acoustid.org) and the [Cover Art Archive](https://coverartarchive.org), which are free because people contribute. If sleeve asks about an album that isn't there, adding it helps the next person.

Want to work on it? [CONTRIBUTING.md](CONTRIBUTING.md) has the setup. The license is [Apache 2.0](LICENSE).
