---
title: What leaves your network
icon: mdi:incognito
order: 4
createTime: 2026/12/28 23:50:00
permalink: /understanding/privacy/
---

Your music never leaves the server. sleeve asks three services what it is, two more if you want genre, tempo and mood, one more if you want a second opinion, and tells your Jellyfin what's new.

| Service | sleeve sends | Without it |
| ------- | ------------ | ---------- |
| [MusicBrainz](https://musicbrainz.org) | Disc layouts, names of artists, albums and songs, and ids | Nothing can be identified. Drops wait until it answers |
| [AcoustID](https://acoustid.org) | Fingerprints and lengths, with your keys. If you [share your matches](../guides/share-matches.md), also which recording you chose | Files with poor tags wait in the inbox |
| [Cover Art Archive](https://coverartarchive.org) | Ids of releases | Covers come from your files |
| [ListenBrainz](https://listenbrainz.org) and [AcousticBrainz](https://acousticbrainz.org), only if you [switch it on](../guides/details.md) | Ids of recordings | Genres come from your files. Tempo and mood stay empty |
| [Apple's iTunes store](https://performance-partners.apple.com/search-api), only if you [name a country](../reference/settings.md#itunes) | Names of artists and songs | Songs wait while MusicBrainz is overloaded |
| Your Jellyfin | The folders that changed | Jellyfin finds the music on its next scan |
| Your AudioMuse-AI, only if you [connect it](../guides/audiomuse.md) | That there's new music, but not which | You start the analysis yourself |

MusicBrainz, the Cover Art Archive, ListenBrainz and AcousticBrainz also learn that sleeve is asking, and which version. AcoustID gets your personal key, so it can tell your lookups from other people's.

ListenBrainz is known for collecting what people listen to. sleeve doesn't know what you play, and it only asks there for genres, without an account.

File names and folders aren't sent as such, but if a file has no tags, words from its name can become part of a search.

sleeve has no telemetry and doesn't look for updates.

## Being a good guest

These services are free and run by volunteers. sleeve sends at most one request per second to MusicBrainz, the Cover Art Archive and ListenBrainz, waits two seconds between requests to AcousticBrainz and three to Apple, stays below AcoustID's limit of three, and remembers every answer, so the same question is never asked twice. If a service is overloaded, the drop pauses instead of pushing, and the breaks grow from one minute to fifteen.

If you use sleeve a lot, consider [supporting MusicBrainz](https://metabrainz.org/donate).

## Offline

`sleeve serve --offline` sends nothing at all and works with remembered answers. New music ends in the inbox.
