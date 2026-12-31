---
title: Settings
icon: mdi:tune
order: 2
createTime: 2026/12/28 23:50:00
permalink: /reference/settings/
---

sleeve reads environment variables. With `compose.yaml` they go into the `.env` file next to it, and `docker compose up -d` applies a change.

## In `.env`

| Variable | Default | Meaning |
| -------- | ------- | ------- |
| `SLEEVE_UID`, `SLEEVE_GID` | none, required | Numbers of the user and group that own the music |
| `SLEEVE_MEDIA` | `/volume1/Media` | Folder on the server that holds `Music/` and `.sleeve/` |
| `SLEEVE_IMAGE` | `ghcr.io/spechtlabs/sleeve:latest` | The image. `:v0.1.0` instead of `:latest` pins a version |
| `TZ` | `Europe/Berlin` | Time zone |

These belong to `compose.yaml` and not to sleeve itself.

## Access

### `SLEEVE_USERS`

Tailscale logins that may use the page, separated by commas. Empty lets everybody in who reaches the port.

With the sign-in below, these are email addresses or user names at the provider, and empty lets nobody in except the groups.

### `SLEEVE_ORIGINS`

Full addresses of the page, separated by commas, such as `https://sleeve.example.ts.net`. Requests from other sites are refused. A sign-in returns to the address it started at.

### `SLEEVE_OIDC_ISSUER`, `SLEEVE_OIDC_CLIENT_ID`, `SLEEVE_OIDC_CLIENT_SECRET`

An OpenID Connect provider that signs people in, and sleeve's client there. The redirect address is `/auth/callback` on the page. sleeve then ignores the header of Tailscale Serve. If only some of these are set, sleeve refuses to start. [Open it to yourself only](../guides/access.md#let-sleeve-sign-people-in) has the steps.

### `SLEEVE_OIDC_GROUPS`

Groups that may use the page, separated by commas. They have to be in the token as `groups`.

## Services

### `SLEEVE_ACOUSTID_KEY`

Application key for lookups by sound, free from [acoustid.org](https://acoustid.org/new-application). Without it, sleeve only recognises music by disc layout, names and lengths.

### `SLEEVE_ACOUSTID_USER_KEY`

Your personal AcoustID key. Sign in at [acoustid.org/api-key](https://acoustid.org/api-key) and copy it. From 1 January 2027, AcoustID refuses lookups without it, and drops with new songs pause until you add it.

### `SLEEVE_ACOUSTID_SHARE`

`true` passes the matches that you make by hand on to AcoustID, so the next person with that recording gets an answer. It's off by default and needs both keys. [Share your matches](../guides/share-matches.md) says what is sent and when.

### `SLEEVE_DETAILS`

`true` looks up genre, tempo and mood on ListenBrainz and AcousticBrainz. It's off by default, because it asks two more services. The Library page offers what it found, and new songs get a missing genre right away. See [Add genre, tempo and mood](../guides/details.md).

### `SLEEVE_USER_AGENT`

How sleeve introduces itself to MusicBrainz, the Cover Art Archive, ListenBrainz and AcousticBrainz. MusicBrainz asks for a way to reach whoever is responsible, so the default names sleeve, its version and its page on GitHub. It says nothing about you.

### `SLEEVE_JELLYFIN_URL`, `SLEEVE_JELLYFIN_KEY`, `SLEEVE_JELLYFIN_PATH`

Address of Jellyfin, an API key, and the library as Jellyfin sees it. In `compose.yaml` they default to `http://host.docker.internal:8096`, nothing, and `/data/media/Music`. Without a key, sleeve doesn't contact Jellyfin.

### `SLEEVE_SONG_IDS`

`true` gives every song that has no MusicBrainz track number a permanent ID at the next start, in the tag `SLEEVE_ID`. It's off by default, because it changes files you already have. [Connect Navidrome](../guides/navidrome.md) says what it's for.

## Folders

The image sets these. You only need them when you run the binary yourself.

| Variable | Flag | In the image | Meaning |
| -------- | ---- | ------------ | ------- |
| `SLEEVE_LIBRARY` | `--library` | `/media/Music` | The folder that Jellyfin reads |
| `SLEEVE_WORK` | `--work` | `/media/.sleeve` | sleeve's own folder, on the same mount |
| `SLEEVE_DATA` | `--data` | `/data` | Folder for the database, on a local disk |
| `SLEEVE_LISTEN` | `--listen` | `0.0.0.0:8337` | Address of the web page |

Outside the image, `ffmpeg`, `ffprobe` and `fpcalc` have to be on the `PATH`.
