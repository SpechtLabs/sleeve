---
title: Share your matches
icon: mdi:gift-outline
order: 15
createTime: 2026/12/30 01:30:00
permalink: /guides/share-matches/
---

[AcoustID](https://acoustid.org) recognizes music because people told it which fingerprint belongs to which recording. When you identify a song by hand in the inbox, sleeve can pass that on. The next person with the same recording then gets an answer, and so do you if you ever drop it again.

It's off until you switch it on.

## Switch it on

Add this to `.env`. You need [both AcoustID keys](../reference/settings.md#sleeve-acoustid-key) already:

```shell
SLEEVE_ACOUSTID_SHARE=true
```

Then recreate the container with `docker compose up -d`.

## What is sent

For each song: its fingerprint, its length, the file format, the bitrate and the id of the MusicBrainz recording you chose. Your music, file names and folders stay where they are. Submissions belong to the AcoustID account of your user key and end up in AcoustID's public database.

sleeve only sends a match if

- **you made it.** You picked a recording or a release in the inbox. What sleeve identified by itself isn't sent, and neither are names you typed, because they have no id.
- **AcoustID doesn't have it yet.**
- **it's plausible.** The file isn't damaged, and its length is at most seven seconds off. If you picked a whole release, songs that only fit by their length stay out, and so does a song that AcoustID is sure is something else.

## Change your mind

AcoustID has no way to take a match back, so sleeve waits for 24 hours. Until then, **Undo this** in the [history](undo.md) or another answer stops it. The history shows what's waiting and what was sent.

While the setting is off, nothing goes out. What was waiting continues when you switch it on again.
