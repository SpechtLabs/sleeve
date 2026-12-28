---
title: Update
icon: mdi:update
order: 21
createTime: 2026/12/28 23:50:00
permalink: /guides/update/
---

An update can't interrupt anything important: sleeve writes down every change before it starts, and finishes it after the restart. An import that was running continues.

## An image you built

```shell
cd sleeve && git pull
docker build -f deploy/Dockerfile -t sleeve:local .
```

On a NAS, copy it over as you did [when you installed it](install-synology.md). Then:

```shell
docker compose up -d
```

## A released image

Once there are [releases](https://github.com/SpechtLabs/sleeve/releases), remove `SLEEVE_IMAGE` from `.env`, or set it to a version such as `ghcr.io/spechtlabs/sleeve:0.1.0`:

```shell
docker compose pull && docker compose up -d
```

## After a change to `.env`

Also `docker compose up -d`. A restart alone keeps the old settings.

## Check it worked

```shell
docker compose exec sleeve sleeve version
docker compose ps
```

The second command says `healthy` after about half a minute.

## Go back

Start the older image again. If it doesn't understand the newer database, [restore a copy](backup.md#restore-the-database) from before the update.
