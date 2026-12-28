---
title: Commands and settings
icon: mdi:terminal
createTime: 2026/10/05 12:00:00
permalink: /reference/cli/
---

Every command takes `--help`.

## sleeve serve

Runs the web page and works on what arrives. The container starts it.

| Flag | What it does |
| ---- | ------------ |
| `--listen` | The address of the web page, `127.0.0.1:8337` by default |
| `--workers` | Files to check at the same time, half of the processors by default |
| `--offline` | Use remembered answers only and send nothing over the network |

## sleeve import

```shell
sleeve import ~/Downloads/some-album
```

Copies a folder or a file and sorts it in. The source is only read. An interrupted import continues first; without a folder, that's all it does. Don't run it while `sleeve serve` uses the same database.

## sleeve scan

Reads the library again and rebuilds the index from the tags. Run it after you changed files by hand. Stop `sleeve serve` first.

## sleeve version

Shows the version, the commit and the platform.

## Settings

| Variable | Flag | Meaning |
| -------- | ---- | ------- |
| `SLEEVE_LIBRARY` | `--library` | The music folder that Jellyfin reads |
| `SLEEVE_WORK` | `--work` | sleeve's own folder, on the same mount |
| `SLEEVE_DATA` | `--data` | Folder for the database, on a local disk |
| `SLEEVE_LISTEN` | `--listen` | Address of the web page |
| `SLEEVE_USERS` | | Tailscale logins that may use the page, separated by commas. Empty lets everybody in who reaches the port |
| `SLEEVE_ORIGINS` | | Full addresses of the page, if a proxy changes the host name |
| `SLEEVE_ACOUSTID_KEY` | | Key for lookups by sound |
| `SLEEVE_USER_AGENT` | | What MusicBrainz sees. It asks for a way to contact you |
| `SLEEVE_JELLYFIN_URL` | | Jellyfin's address |
| `SLEEVE_JELLYFIN_KEY` | | A Jellyfin API key |
| `SLEEVE_JELLYFIN_PATH` | | The library as Jellyfin sees it, such as `/data/media/Music` |

## The watched folder

Rip software can write into `drop/` below sleeve's own folder. sleeve takes a folder from there once nothing in it has changed for a minute.

## Backups

The library is ordinary files with ordinary tags. If the database is lost, `sleeve serve` reads the library again; history, inbox and rules are gone then. It writes a copy of the database to `backup/` in the data folder every day and keeps seven.

## Exit status

| Status | Meaning |
| ------ | ------- |
| 0 | The command succeeded. |
| 1 | The command failed, after printing why. |
