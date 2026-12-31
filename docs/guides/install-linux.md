---
title: Install on another server
icon: mdi:linux
order: 2
createTime: 2026/12/28 23:50:00
permalink: /guides/install-linux/
---

sleeve is one container without any service beside it, so every machine with Docker and Compose can run it.

## 1. Prepare the folders

Pick the folder that holds your library's folder. sleeve needs both the library and its own folder below a single mount, or it refuses to start.

```shell
sudo mkdir -p /opt/sleeve/data
sudo chown 1000:1000 /opt/sleeve/data
```

Use the numbers of the user who owns your music in place of `1000:1000`. Keep `data` on a local disk: SQLite and network shares don't go together.

## 2. Get the image

Copy [compose.yaml](https://github.com/SpechtLabs/sleeve/blob/main/deploy/compose.yaml) and [sleeve.yaml](https://github.com/SpechtLabs/sleeve/blob/main/deploy/sleeve.yaml) to `/opt/sleeve/`. The first one names the released image, which exists for Intel, AMD and ARM machines, so there's nothing to build:

```shell
docker pull ghcr.io/spechtlabs/sleeve:latest
```

## 3. Write the settings

Everything about you goes into `sleeve.yaml`. Numbers, paths and keys go into `/opt/sleeve/.env`:

```shell
SLEEVE_UID=1000
SLEEVE_GID=1000
SLEEVE_MEDIA=/srv/media
SLEEVE_ACOUSTID_KEY=your-key
SLEEVE_ACOUSTID_USER_KEY=your-other-key
TZ=Europe/Berlin
```

With `SLEEVE_MEDIA=/srv/media`, the library is `/srv/media/Music`. `jellyfin.path` in `sleeve.yaml` is the same folder as Jellyfin's own container sees it. [Settings](../reference/settings.md) explains each one.

## 4. Start it

```shell
cd /opt/sleeve && docker compose up -d && docker compose logs -f
```

Wait for `sleeve is ready`, and check `curl http://127.0.0.1:8337/healthz`.

The page listens on the server itself and nowhere else. [Open it to yourself only](access.md) shows how to reach it.

::: tip Btrfs and XFS
On file systems that can share blocks between files, a working copy costs neither time nor space. sleeve uses that by itself. Elsewhere it copies, and needs room for one album more.
:::
