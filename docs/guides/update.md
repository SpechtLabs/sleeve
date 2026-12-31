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

## After a change to the settings

| You changed | Run |
| ----------- | --- |
| `sleeve.yaml` | `docker compose restart sleeve` |
| `.env` or `compose.yaml` | `docker compose up -d` |

The other way round, neither command notices the change.

## Move your settings into the file

Until 0.1.9, all settings were in `.env`. That still works. To move them, take the new `compose.yaml` and `sleeve.yaml` from the [repository](https://github.com/SpechtLabs/sleeve/tree/main/deploy), and copy every value over: `SLEEVE_OIDC_ISSUER` is `issuer` under `oidc`, and so on. Then delete it from `.env`, because a variable beats the file. sleeve warns about each one that does, and `docker compose exec sleeve sleeve config` shows where every setting comes from.

## Check it worked

```shell
docker compose exec sleeve sleeve version
docker compose ps
```

The second command says `healthy` after about half a minute.

## Go back

Start the older image again. If it doesn't understand the newer database, [restore a copy](backup.md#restore-the-database) from before the update.
