---
title: Add genre, tempo and mood
icon: mdi:metronome
order: 16
createTime: 2026/12/31 16:00:00
permalink: /guides/details/
---

Smart playlists need more than names. sleeve can look up the genre, the tempo and the mood of your songs and offer them on the Library page. Navidrome and most other servers read all of them from the files.

It's off until you switch it on.

## Switch it on

In `sleeve.yaml`:

```yaml
details: true
```

Then run `docker compose restart sleeve`.

sleeve now goes through your library, in the background and only once. No file changes yet. AcousticBrainz can take half a minute per answer, so a library of 3,000 songs needs an hour or two. The Library page shows how far it is.

## Look, then write

1. Open **Library** and press **New details**. Next to each song stands what sleeve found.
2. Start with an album or two: tick them, and press **Write them into 24 songs**.
3. If you like it, select nothing and press the button for all the others.

Large libraries are written in portions of 100 songs. Keep the page open while that runs, or press **Stop after these**. Each portion is an entry in the [history](undo.md), and you can undo it there.

Only empty fields are filled. A genre you have stays, even if sleeve would call it something else. As always, sleeve proves that the audio is the same before it replaces a file.

A file that got new tags is a new file to backup and sync programs, so they'll copy it again.

## Where it comes from

| What | From | How sleeve chooses |
| ---- | ---- | ------------------ |
| Genre | The other songs of the album, or else [ListenBrainz](https://listenbrainz.org) | The genre that most people gave the album. If there's none, the song's, then the artist's |
| Tempo | [AcousticBrainz](https://acousticbrainz.org) | As measured, in beats per minute |
| Mood | AcousticBrainz | *aggressive*, *danceable*, *party*, *relaxed* and *sad*, and only if it's very sure. Most songs get none |

Songs need a MusicBrainz recording id, which sleeve gives to everything it identified.

Measured doesn't mean right. A tempo can be half or double of what you'd tap, and a steady beat makes some metal *danceable*.

## New music

A new song without a genre gets one while sleeve files it. Tempo and mood show up under **New details** a little later, if AcousticBrainz knows the song. It stopped collecting in 2022, so it knows nothing newer.
