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

## Try it in a folder of its own

For a first test, point sleeve at an empty folder that neither Jellyfin nor Synology Drive knows. Create `/volume1/docker/sleeve/try`, give it to the same user, and set `SLEEVE_MEDIA=/volume1/docker/sleeve/try` in the `.env` below. Without a proxy, an SSH tunnel is enough to open the page on `http://localhost:8337`:

```shell
ssh -L 8337:127.0.0.1:8337 you@nas
```

Leave `SLEEVE_USERS` empty for that, since only Tailscale Serve says who is asking. Afterwards, remove the setting, fill in `SLEEVE_USERS`, and empty `data/`.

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

Another shared folder goes into `SLEEVE_MEDIA`. `id` prints the user and group on the NAS. The [AcoustID key](https://acoustid.org/new-application) is free. You find the Jellyfin key under Dashboard, API keys.

```shell
mkdir -p data && sudo chown 1026:100 data
sudo /usr/local/bin/docker compose up -d
sudo /usr/local/bin/docker compose logs -f
```

The log says `sleeve is ready`, or which folder it can't use.

## Open it to yourself only

The container listens on the NAS itself and nowhere else. Tailscale Serve passes requests on and adds who is asking:

```shell
sudo /var/packages/Tailscale/target/bin/tailscale serve --bg --https=8337 http://127.0.0.1:8337
```

`SLEEVE_USERS` decides who may use the page. Don't publish the port on the network instead: whoever reaches it directly can claim to be you.

## Tell Jellyfin

Add a music library with the folder `/data/media/Music`, enable MusicBrainz as a source, and let the embedded tags win. sleeve announces every new album, so it shows up without a scan.

## Update

```shell
sudo /usr/local/bin/docker compose pull && sudo /usr/local/bin/docker compose up -d
```

An import that was running continues after the restart.
