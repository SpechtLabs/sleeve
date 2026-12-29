---
title: What leaves your network
icon: mdi:incognito
order: 4
createTime: 2026/12/28 23:50:00
permalink: /understanding/privacy/
---

Your music never leaves the server. sleeve asks three services what it is, and tells your Jellyfin what's new.

| Service | sleeve sends | Without it |
| ------- | ------------ | ---------- |
| [MusicBrainz](https://musicbrainz.org) | Disc layouts, names of artists, albums and songs, and ids | Nothing can be identified. Drops wait until it answers |
| [AcoustID](https://acoustid.org) | Fingerprints and lengths, with your keys. If you [share your matches](../guides/share-matches.md), also which recording you chose | Files with poor tags wait in the inbox |
| [Cover Art Archive](https://coverartarchive.org) | Ids of releases | Covers come from your files |
| Your Jellyfin | The folders that changed | Jellyfin finds the music on its next scan |

MusicBrainz and the Cover Art Archive also learn that sleeve is asking, and which version. AcoustID gets your personal key, so it can tell your lookups from other people's.

File names and folders aren't sent as such, but if a file has no tags, words from its name can become part of a search.

sleeve has no telemetry and doesn't look for updates.

## Being a good guest

These services are free and run by volunteers. sleeve sends at most one request per second to MusicBrainz and the Cover Art Archive, stays below AcoustID's limit of three, and remembers every answer, so the same question is never asked twice. If a service is overloaded, the drop pauses instead of pushing, and the breaks grow from one minute to fifteen.

If you use sleeve a lot, consider [supporting MusicBrainz](https://metabrainz.org/donate).

## Offline

`sleeve serve --offline` sends nothing at all and works with remembered answers. New music ends in the inbox.
