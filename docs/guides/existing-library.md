---
title: Start with an existing library
icon: mdi:bookshelf
order: 5
createTime: 2026/12/28 23:50:00
permalink: /guides/existing-library/
---

You can point sleeve at a folder full of music. It reads everything and changes nothing.

## What happens on the first start

sleeve decodes every song once, to know its quality, its sound and whether it's damaged. For a few thousand songs on a NAS that takes an hour or more. Until it's done the page shows how far it is; then it opens by itself, and the log says `read the library` and `sleeve is ready`. If you interrupt it, it continues where it was. Later starts take seconds.

Your files keep their names, tags and places. sleeve only touches one of them when you drop something that belongs to it.

## What it recognises

| Your files have | sleeve |
| --------------- | ------ |
| MusicBrainz ids in their tags, as Picard and beets write them | Knows the album. It fills gaps and replaces worse copies |
| Ordinary tags without ids | Recognises single songs by sound and name, but not the album as a whole |

In the second case, dropping a better copy of an album gives you a **second folder** next to the old one, named after the edition. Nothing is lost, but you tidy up by hand.

If most of your library has no ids, there's a cleaner way: start with an empty library and drop the old one onto the page, or import it on the server:

```shell
docker compose stop sleeve
docker compose run --rm -v /path/to/old-music:/old:ro sleeve import /old
docker compose up -d
```

`import` only reads the source. It needs room for a second copy of everything, and MusicBrainz allows one request per second, so plan a night for a large library. You can interrupt it and run it again.

## Folders sleeve leaves alone

While reading, sleeve skips everything whose name begins with `.`, `@` or `#`, such as Synology's `@eaDir`, and files that aren't FLAC, MP3, Opus, Ogg or M4A.

## After you changed files by hand

sleeve compares its list with your folders every five minutes. Songs you move or rename stay known, songs you delete are forgotten, and songs you copy into the library are taken in as they are. You can delete an album and drop it again to have it sorted from scratch.

sleeve keeps the tags of a file that you move. If you rename a folder to make it an album, change the album on the [Library page](library.md) as well, or do it only there: then the folder follows.

sleeve doesn't notice tags that you edited with another program. Tell it:

```shell
docker compose stop sleeve
docker compose run --rm sleeve scan
docker compose up -d
```
