---
title: Update
icon: mdi:update
order: 21
createTime: 2026/12/28 23:50:00
permalink: /guides/update/
---

An update can't interrupt anything important: sleeve writes down every change before it starts, and finishes it after the restart. An import that was running continues.

## A released image

```shell
docker compose pull && docker compose up -d
```

If you pinned a version in `.env`, change it first, for example to `SLEEVE_IMAGE=ghcr.io/spechtlabs/sleeve:v0.1.0`. The [releases](https://github.com/SpechtLabs/sleeve/releases) say what changed.

## An image you built

With `SLEEVE_IMAGE=sleeve:local` in `.env`:

```shell
cd sleeve && git pull
docker build -f deploy/Dockerfile -t sleeve:local .
```

Then run `docker compose up -d` next to your `compose.yaml`.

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
