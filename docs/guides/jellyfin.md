---
title: Connect Jellyfin
icon: mdi:play-network
order: 4
createTime: 2026/12/28 23:50:00
permalink: /guides/jellyfin/
---

Jellyfin reads the folder that sleeve fills. Connect the two, and a new album shows up without a scan.

## Create the music library

In Jellyfin, open **Dashboard > Libraries > Add Media Library**:

1. Choose the content type **Music**.
2. Add one folder: your library as Jellyfin's container sees it, such as `/data/media/Music`. Don't add the folder above it, because `.sleeve` is in there.
3. Prefer embedded tags over file names, and leave MusicBrainz enabled. sleeve writes the MusicBrainz ids into every file it could match, so Jellyfin finds the right artist and album instead of searching.

## Announce new albums

1. Open **Dashboard > API Keys** and create a key called `sleeve`.
2. Add it to sleeve's `.env`:

   ```shell
   SLEEVE_JELLYFIN_KEY=the-key
   ```

3. Run `docker compose up -d`.

Two more settings have defaults that may not fit you:

| Setting | Default in `compose.yaml` | Change it if |
| ------- | ------------------------- | ------------ |
| `SLEEVE_JELLYFIN_URL` | `http://host.docker.internal:8096` | Jellyfin doesn't listen on port 8096 of the same machine |
| `SLEEVE_JELLYFIN_PATH` | `/data/media/Music` | Jellyfin's container mounts the library somewhere else |

The path matters most. sleeve says "something changed in this folder", and Jellyfin ignores a folder it doesn't know.

## Check it worked

Drop an album. It appears in Jellyfin a minute or so after sleeve shelved it. If it doesn't, look for `Jellyfin` in `docker compose logs sleeve`: a refused key and an unreachable address are both written there.

sleeve never waits for Jellyfin. If the media server is down, it finds the music on its next scan.
