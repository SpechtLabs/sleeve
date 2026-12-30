---
title: Connect Navidrome
icon: mdi:playlist-music
order: 4
createTime: 2026/12/30 16:30:00
permalink: /guides/navidrome/
---

Navidrome finds new music by itself. It only needs help with new names: when a song gets another title or artist, Navidrome takes it for a different song and drops it from every playlist. Stars and play counts go with it.

sleeve gives songs a permanent ID for this. Tell Navidrome to look at it, and a song stays the same song whatever you call it.

## Let Navidrome read the ID

1. Put [`navidrome.toml`](https://github.com/SpechtLabs/sleeve/blob/main/deploy/navidrome.toml) next to Navidrome's compose file:

   ```toml
   PID.Track = "sleeve_id|musicbrainz_trackid|albumid,discnumber,tracknumber,title"

   [Tags.sleeve_id]
   Aliases = ["sleeve_id", "txxx:sleeve_id", "----:com.apple.itunes:sleeve_id"]
   ```

2. Mount it, and say where it is:

   ```yaml
   services:
     navidrome:
       volumes:
         - ./navidrome.toml:/navidrome.toml:ro
       environment:
         ND_CONFIGFILE: /navidrome.toml
   ```

3. Run `docker compose up -d`. Navidrome reads the whole library once more. Your playlists stay as they are.

If you already have a configuration file, add the lines there. `PID.Track` has to stand above the first line in square brackets.

## Give your songs an ID

Songs that sleeve matched to an album carry the number of their track on MusicBrainz, and that's enough. All the others need an ID, for example covers from YouTube.

1. Add this to sleeve's `.env`:

   ```shell
   SLEEVE_SONG_IDS=true
   ```

2. Run `docker compose up -d`. sleeve writes the ID into the songs that have nothing else to go by, and checks that their audio stays the same. History shows how many there were.
3. Let Navidrome scan once before you rename anything. It has to see the ID under the old name first.

New songs get their ID when sleeve shelves them, so this happens only once.

## What it can't do

- Songs that a playlist lost earlier don't come back. Add them again.
- Another program that renames a file and removes the tag `SLEEVE_ID` breaks the link.
- A song that you delete is gone from its playlists.
