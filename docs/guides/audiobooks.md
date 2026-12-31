---
title: Keep audiobooks apart
icon: mdi:book-music
order: 9
createTime: 2026/12/31 20:00:00
permalink: /guides/audiobooks/
---

An audiobook among your albums is a nuisance: shuffle plays chapter 14, and MusicBrainz rarely knows it. Give sleeve a second folder, and it moves audiobooks and radio plays there.

## Switch it on

1. Create a folder next to your music, for example `Books`. It has to be in the same shared folder, because sleeve moves files and never copies them.
2. Add it to `sleeve.yaml`, as the container sees it:

   ```yaml
   books: /media/Books
   ```

3. Run `docker compose restart sleeve`.

In Jellyfin, add that folder as a library of the content type **Books**. If Jellyfin is [connected](jellyfin.md), sleeve announces new audiobooks as well.

## What sleeve recognises

| It's an audiobook if | Then sleeve |
| -------------------- | ----------- |
| The genre says so, such as *Audiobook*, *Speech* or *Hörbuch* | Moves it |
| Album, artist or folder say so, such as *unabridged* or *Hörspiel* | Moves it |
| All files are `.m4b` | Moves it |
| MusicBrainz lists it as an audiobook or a radio play | Moves it |
| Nobody knows it, it's at least 20 minutes long, and most of it sounds like talking | Moves it |
| Nobody knows it, and about half of it sounds like talking | Asks you |

The folder is called `Author/Title`, as far as the tags agree on them, or else like the folder you dropped. Loose files without a folder get one named after the file; "Part 1" and "Part 2" of the same title share it.

Tags, file names and disc folders stay as they came, down to the last byte. If exactly the same file is among your audiobooks already, sleeve keeps that one and drops the new copy.

## Correct it

- sleeve took music for an audiobook: open **History** and press **Undo this**. The files wait in the inbox, and sleeve won't move them a second time.
- An audiobook ended up in the inbox: press <kbd>B</kbd>. For several, press <kbd>S</kbd>, tick them and choose **To my audiobooks**.
- An audiobook was filed as music before you switched this on: undo its import in **History**, then drop it again.
