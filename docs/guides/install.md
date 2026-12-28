---
title: Install on a NAS
icon: mdi:download
createTime: 2026/10/05 12:00:00
permalink: /guides/install/
---

This guide sets sleeve up on a Synology NAS that already runs Jellyfin. Other servers work the same way with other paths.

## Choose the folders

sleeve needs the library and its own folder on **one mount**, because it moves finished albums with a rename. With a shared folder called `Media`, that's:

| Folder | In the container | What's in it |
| ------ | ---------------- | ------------ |
| `/volume1/Media/Music` | `/media/Music` | The library, for Jellyfin |
| `/volume1/Media/.sleeve` | `/media/.sleeve` | Files that arrive, and the attic |
| `/volume1/docker/sleeve/data` | `/data` | The database |

If Synology Drive syncs the shared folder to your computers, exclude `.sleeve` there. It holds copies of everything that arrives.

Music that's in `Music` already stays as it is. sleeve reads it on the first start, which takes a few hours for a large library on a NAS.

## Start the container

Copy [compose.yaml](https://github.com/SpechtLabs/sleeve/blob/main/deploy/compose.yaml) to `/volume1/docker/sleeve/`, and write `.env` next to it:

```shell
SLEEVE_UID=1026
SLEEVE_GID=100
SLEEVE_ACOUSTID_KEY=your-key
SLEEVE_USERS=you@example.com
SLEEVE_ORIGINS=https://sleeve.your-tailnet.ts.net
SLEEVE_JELLYFIN_KEY=another-key
```

`id` prints the user and group on the NAS. The [AcoustID key](https://acoustid.org/new-application) is free. You find the Jellyfin key under Dashboard, API keys.

```shell
mkdir -p data && sudo chown 1026:100 data
sudo docker compose up -d
sudo docker compose logs -f
```

The log says `sleeve is ready`, or which folder it can't use.

## Open it to yourself only

The container listens on the NAS itself and nowhere else. Tailscale Serve passes requests on and adds who is asking:

```shell
sudo tailscale serve --bg --https=8337 http://127.0.0.1:8337
```

`SLEEVE_USERS` decides who may use the page. Don't publish the port on the network instead: whoever reaches it directly can claim to be you.

## Tell Jellyfin

Add a music library with the folder `/data/media/Music`, enable MusicBrainz as a source, and let the embedded tags win. sleeve announces every new album, so it shows up without a scan.

## Update

```shell
sudo docker compose pull && sudo docker compose up -d
```

An import that was running continues after the restart.
