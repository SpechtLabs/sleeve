---
title: Files, names and tags
icon: mdi:folder-music
order: 3
createTime: 2026/12/28 23:50:00
permalink: /reference/files/
---

## The library

```text
Music/
  Album Artist/
    Album (Year)/
      01 - Title.flac
    Album [Edition] (Year)/
      1-01 - Title.flac
    Singles/
      Title.mp3
```

- The year is the one of the first release, not of your pressing.
- An edition appears in brackets if the album's plain name is taken.
- Albums on several discs put the disc number before the track number.
- A compilation is filed under `Various Artists`, or whatever MusicBrainz credits.
- An artist keeps the spelling that your library already uses.

File names work on macOS, Linux, Windows and over SMB. `:` becomes ` - `, `"` becomes `'`, `/` becomes `-`, and `?` disappears. Accents are written in composed form (NFC).

## Audiobooks

With the setting [`books`](settings.md#books), they go to a folder of their own:

```text
Books/
  Author/
    Title/
      the files, with the names and disc folders they came with
```

Author and title come from the tags if all files agree. If they don't, the folder keeps the name you dropped it with. Pictures next to the files come along.

## sleeve's own folder

| Folder | Holds |
| ------ | ----- |
| `.sleeve/drop/` | The watched folder, see [Add music](../guides/add-music.md#from-rip-software) |
| `.sleeve/incoming/` | Files of running drops, and those that wait in the inbox |
| `.sleeve/work/` | Copies while sleeve tags them |
| `.sleeve/attic/` | Replaced and discarded files, in a folder per drop |

`data/` holds `sleeve.db` and seven daily copies in `backup/`.

## Formats

| You drop | In the library |
| -------- | -------------- |
| FLAC, MP3, Opus, Ogg Vorbis, WMA | The same |
| AAC, ALAC | The same audio in an `.m4a` file |
| WAV, AIFF, APE, WavPack | FLAC, without changing a sample |
| A video | Its audio track, unchanged |
| Other lossy formats | Nothing yet. The file waits in the inbox, and sleeve says that it can't tag it |

sleeve never converts lossy audio. It recognises files by content, so a wrong or missing extension doesn't matter.

Text files, documents, archives and system files are counted by their extension and moved to the attic. sleeve doesn't open them, with two exceptions: cue sheets, and pictures that may become the cover.

## Tags

When sleeve files a song, it writes one clean set and removes everything else, including leftovers of old tag formats. A change on the Library page touches only the fields you change.

| Tag | From |
| --- | ---- |
| Title, artist, album, album artist | MusicBrainz, or your answer |
| Every artist of the song and of the album on their own (`ARTISTS`, `ALBUMARTISTS`) | MusicBrainz, if it lists several. Artist and album artist keep the credit as it's printed |
| Producer (`PRODUCER`) | MusicBrainz, if the artist credit says "prod." They leave the artist |
| Track, disc and their totals | MusicBrainz |
| Year, original date, release date | MusicBrainz. Singles keep your year if it's earlier |
| Genre | Your files. Fillers such as *Other* or *Unknown* are dropped. With [details](../guides/details.md) switched on, ListenBrainz fills in what's missing |
| Tempo (`BPM`), mood (`MOOD`) | AcousticBrainz, only with details switched on and after you agreed |
| MusicBrainz ids for recording, track, release, release group and artists | MusicBrainz |
| `SLEEVE_ID`, a permanent ID | sleeve, if the song has no MusicBrainz track id or loses it. [Navidrome](../guides/navidrome.md) can use it |
| Front cover | Cover Art Archive, your pictures or your files, whichever is largest. JPEG, at most 1200 pixels |

Guests stay in the track's artist and never in the album artist. MP3 files get ID3v2.3, the version that old players and iPods understand.
