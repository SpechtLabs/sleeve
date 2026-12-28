---
title: Install on a Synology NAS
icon: mdi:nas
order: 1
createTime: 2026/10/05 12:00:00
permalink: /guides/install-synology/
---

This guide puts sleeve on a Synology NAS that already runs Jellyfin in Container Manager. At the end you open sleeve from any of your devices, and nobody else can.

You need SSH access with an administrator account and a shared folder with your music, called `Media` here.

## 1. Decide about the folders

sleeve moves finished albums with a rename, so that an album is either there or not. A rename only works inside **one mount**. The library and sleeve's own folder therefore share one:

| On the NAS | In the container | What's in it |
| ---------- | ---------------- | ------------ |
| `/volume1/Media/Music` | `/media/Music` | The library that Jellyfin reads |
| `/volume1/Media/.sleeve` | `/media/.sleeve` | Files that arrive, and the attic |
| `/volume1/docker/sleeve/data` | `/data` | The database |

::: warning Synology Drive
If Drive syncs the shared folder to your computers, exclude `.sleeve` in the client's selective sync. It holds a copy of everything that arrives, and everything in the attic.
:::

Is there music in `Music` already? Read [Start with an existing library](existing-library.md) first.

## 2. Find the owner of the music

The container runs as the user who owns the files, never as root:

```shell
ls -ln /volume1/Media/Music | head -5
id
```

The third and fourth columns of `ls` are the numbers of the user and the group. If the files belong to somebody else than the user you pick, sleeve can't replace them.

## 3. Get the image

Until the first release, build the image on a computer with Docker and copy it over. The DS923+ and most NAS models with an Intel or AMD processor need `linux/amd64`:

```shell
git clone https://github.com/SpechtLabs/sleeve.git && cd sleeve
docker buildx build --platform linux/amd64 -f deploy/Dockerfile -t sleeve:local --load .
docker save sleeve:local | gzip | ssh you@nas 'cat > /tmp/sleeve.tar.gz'
```

Then, on the NAS:

```shell
sudo /usr/local/bin/docker load -i /tmp/sleeve.tar.gz && rm /tmp/sleeve.tar.gz
```

## 4. Write the settings

Copy [compose.yaml](https://github.com/SpechtLabs/sleeve/blob/main/deploy/compose.yaml) to `/volume1/docker/sleeve/` and create `.env` next to it:

```shell
SLEEVE_IMAGE=sleeve:local
SLEEVE_UID=1026
SLEEVE_GID=100
SLEEVE_ACOUSTID_KEY=your-key
SLEEVE_USERS=you@example.com
SLEEVE_ORIGINS=https://sleeve.your-tailnet.ts.net
```

- `SLEEVE_UID` and `SLEEVE_GID` are the numbers from step 2.
- `SLEEVE_ACOUSTID_KEY` lets sleeve recognise music by its sound. [Register an application](https://acoustid.org/new-application) to get one for free. The key on your AcoustID profile is a different one and doesn't work here.
- `SLEEVE_USERS` and `SLEEVE_ORIGINS` belong to [the next guide](access.md).

The file holds a key, so keep it to yourself: `chmod 600 .env`. If your shared folder isn't `/volume1/Media`, set `SLEEVE_MEDIA`. The [settings reference](../reference/settings.md) has the rest.

::: tip Try it beside your library first
Set `SLEEVE_MEDIA=/volume1/docker/sleeve/try` and create that folder, owned by the same user. sleeve then works on an empty library that neither Jellyfin nor Drive knows about. To switch over, stop the container, remove the setting and empty `data/`.
:::

## 5. Start it

```shell
cd /volume1/docker/sleeve
mkdir -p data && sudo chown 1026:100 data
sudo /usr/local/bin/docker compose up -d
sudo /usr/local/bin/docker compose logs -f
```

The log ends with `sleeve is ready`. If it doesn't, it names the folder it can't use; [Troubleshooting](troubleshooting.md#startup-problems) has the usual reasons.

## Check it worked

```shell
curl http://127.0.0.1:8337/healthz
```

prints `ok` on the NAS. From your computer, port 8337 doesn't answer, and it shouldn't. DSM doesn't allow SSH tunnels either, so continue with [Open it to yourself only](access.md), then [connect Jellyfin](jellyfin.md).
