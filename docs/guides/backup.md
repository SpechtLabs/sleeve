---
title: Back up and restore
icon: mdi:backup-restore
order: 20
createTime: 2026/12/28 23:50:00
permalink: /guides/backup/
---

Your library is ordinary files with ordinary tags. Back it up like any other folder; there's nothing about it that only sleeve could read.

## What else to back up

| Folder | Holds | If you lose it |
| ------ | ----- | -------------- |
| `Music/` | The library | It's gone. Back this up |
| `.sleeve/attic/` | Replaced and discarded copies | Undo doesn't reach back any more |
| `.sleeve/incoming/` | Files that wait in the inbox | Drop them again |
| `data/` | History, questions, rules, remembered answers | sleeve reads the library again and starts with an empty history |

sleeve writes a copy of the database to `data/backup/` every day and keeps seven. Back up those copies rather than `sleeve.db`, which may be in the middle of a change.

## Restore the database

```shell
docker compose stop sleeve
cd data
mkdir -p broken && mv sleeve.db* broken/
cp backup/sleeve-2026-12-27.db sleeve.db
cd .. && docker compose up -d
```

Then let sleeve compare its index with what's really on the disk, because the library has moved on since that day:

```shell
docker compose stop sleeve
docker compose run --rm sleeve scan
docker compose up -d
```

## Start over without a database

Stop the container, move `sleeve.db` and the files next to it away, and start it. sleeve reads the library as it did on the first start. Files that were waiting stay in `.sleeve/incoming/`; move them to `.sleeve/drop/` to have them looked at again.

## Move to another machine

Stop sleeve, copy the media folder with `.sleeve` in it, `data/`, `compose.yaml`, `sleeve.yaml` and `.env`, and start it there. The paths inside the container stay the same, so nothing has to be converted.
