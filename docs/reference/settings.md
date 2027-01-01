---
title: Settings
icon: mdi:tune
order: 2
createTime: 2026/12/28 23:50:00
permalink: /reference/settings/
---

Settings are in `sleeve.yaml`, secrets in `.env`. The [example file](https://github.com/SpechtLabs/sleeve/blob/main/deploy/sleeve.yaml) has every setting you're likely to need. After a change to `sleeve.yaml`, run `docker compose restart sleeve`; after one to `.env`, `docker compose up -d`.

```shell
docker compose exec sleeve sleeve config
```

lists all settings and says where each one comes from. Of a secret it only says whether it's set.

## Where sleeve looks

1. A flag, such as `--workers 2`.
2. A variable. Every setting has one: `oidc.client_id` is `SLEEVE_OIDC_CLIENT_ID`. Lists are separated by commas. An empty variable counts as not set.
3. The file: `/etc/sleeve/sleeve.yaml`, or the one that `--config` or `SLEEVE_CONFIG` names.

sleeve warns if a variable or a flag beats a line in the file. If the file has a setting that doesn't exist, sleeve refuses to start and names it.

## Secrets

These work as variables only. If one is in the file, sleeve refuses to start.

### `SLEEVE_ACOUSTID_KEY`

Application key for lookups by sound, free from [acoustid.org](https://acoustid.org/new-application). Without it, sleeve only recognises music by disc layout, names and lengths.

### `SLEEVE_ACOUSTID_USER_KEY`

Your personal AcoustID key. Sign in at [acoustid.org/api-key](https://acoustid.org/api-key) and copy it. From 1 January 2027, AcoustID refuses lookups without it, and drops with new songs pause until you add it.

### `SLEEVE_JELLYFIN_KEY`

An API key of Jellyfin. Without it, sleeve doesn't contact Jellyfin.

### `SLEEVE_AUDIOMUSE_TOKEN`

The API token of AudioMuse-AI. Without it, sleeve doesn't contact AudioMuse.

### `SLEEVE_OIDC_CLIENT_SECRET`

The secret of sleeve's client at your OpenID Connect provider.

## Access

### `users`

Tailscale logins that may use the page. Empty lets everybody in who reaches the port.

With the sign-in below, these are email addresses or user names at the provider, and empty lets nobody in except the groups.

### `origins`

Full addresses of the page, such as `https://sleeve.example.ts.net`. Requests from other sites are refused. A sign-in returns to the address it started at.

### `oidc.issuer`, `oidc.client_id`

An OpenID Connect provider that signs people in, and sleeve's client there. The redirect address is `/auth/callback` on the page. sleeve then ignores the header of Tailscale Serve. If only some of these are set, sleeve refuses to start. [Open it to yourself only](../guides/access.md#let-sleeve-sign-people-in) has the steps.

### `oidc.groups`

Groups that may use the page. They have to be in the token as `groups`.

## Services

### `jellyfin.url`, `jellyfin.path`

Address of Jellyfin, and the library as Jellyfin sees it. The path is the same as `library` if you leave it out.

### `audiomuse.url`

Address of AudioMuse-AI, such as `http://audiomuse:8000`. sleeve asks it to listen to new music. [Connect AudioMuse-AI](../guides/audiomuse.md) says when.

### `acoustid.share`

`true` passes the matches that you make by hand on to AcoustID, so the next person with that recording gets an answer. It's off by default and needs both keys. [Share your matches](../guides/share-matches.md) says what is sent and when.

### `details`

`true` looks up genre, tempo and mood on ListenBrainz and AcousticBrainz. It's off by default, because it asks two more services. The Library page offers what it found, and new songs get a missing genre right away. See [Add genre, tempo and mood](../guides/details.md).

### `itunes`

The country of an iTunes store, such as `de` or `us`. sleeve then asks Apple's catalogue too when MusicBrainz is overloaded or doesn't know a song, and one of the two is enough. It's off by default, because it asks one more service. Apple gets the artist and the title, and nothing that says who's asking. sleeve takes names, numbers and lengths from there but no pictures, because Apple only allows those next to a link to its store.

### `user_agent`

How sleeve introduces itself to MusicBrainz, the Cover Art Archive, ListenBrainz and AcousticBrainz. MusicBrainz asks for a way to reach whoever is responsible, so the default names sleeve, its version and its page on GitHub. It says nothing about you.

## Files

### `books`

A folder for audiobooks and radio plays, such as `/media/Books`. sleeve moves them there instead of into the music, with their names and tags as they came. The folder has to be on the same mount as `library` and may not be inside it. Without this setting, sleeve treats audiobooks like music. [Keep audiobooks apart](../guides/audiobooks.md) says how it recognises them.

### `song_ids`

`true` gives every song that has no MusicBrainz track number a permanent ID at the next start, in the tag `SLEEVE_ID`. It's off by default, because it changes files you already have. [Connect Navidrome](../guides/navidrome.md) says what it's for.

### `workers`

How many files sleeve checks at the same time. Half of the processor's threads by default.

### `library`, `work`, `data`, `listen`

The image sets these as variables, so a line in the file does nothing there. You only need them when you run the binary yourself.

| Setting | In the image | Meaning |
| ------- | ------------ | ------- |
| `library` | `/media/Music` | The folder that Jellyfin reads |
| `work` | `/media/.sleeve` | sleeve's own folder, on the same mount |
| `data` | `/data` | Folder for the database, on a local disk |
| `listen` | `0.0.0.0:8337` | Address of the web page |

Outside the image, `ffmpeg`, `ffprobe` and `fpcalc` have to be on the `PATH`.

## For `compose.yaml`

These are in `.env` too, but belong to `compose.yaml` and not to sleeve.

| Variable | Default | Meaning |
| -------- | ------- | ------- |
| `SLEEVE_UID`, `SLEEVE_GID` | none, required | Numbers of the user and group that own the music |
| `SLEEVE_MEDIA` | `/volume1/Media` | Folder on the server that holds `Music/` and `.sleeve/` |
| `SLEEVE_IMAGE` | `ghcr.io/spechtlabs/sleeve:latest` | The image. `:v0.1.0` instead of `:latest` pins a version |
| `TZ` | `Europe/Berlin` | Time zone |
