---
title: How sleeve decides
icon: mdi:scale-balance
order: 1
createTime: 2026/10/05 12:00:00
permalink: /understanding/how-it-decides/
---

Most programs that tag music pick the best match. sleeve only accepts a match it can prove, and asks you about the rest. That sounds like more work, but one wrong album among two thousand is hard to find later, and a question takes five seconds.

```mermaid
flowchart TD
  A[Files arrive] --> B[Decode and fingerprint]
  B --> C{Album, single or pile?}
  C --> D[Compare with MusicBrainz]
  D -- proven --> E[Tag a copy]
  D -- not proven --> F[Inbox] --> E
  E --> G{Same audio?}
  G -- yes --> H{Already there?}
  G -- no --> F
  H -- no --> I[(Library)]
  H -- better --> I
  H -- not better --> J[(Attic)]
```

## Three kinds of proof

**The disc layout.** The songs of an untouched CD rip have exactly the lengths of the CD's tracks, down to 1/75 of a second. If MusicBrainz knows a disc with those dozen numbers in that order, there's little left to doubt. The titles still have to agree.

**The sound.** AcoustID recognises a recording by its fingerprint, whatever the file is called. It has a weakness: people send in the fingerprints together with wrong tags. The fingerprint of a cover may lead to the original artist, and a single's fingerprint to three mixes. So a fingerprint never decides alone.

**Names and lengths.** A title counts if it's the same version, because *live* and *acoustic* aren't details. The length may be a few seconds off.

For an album, every file has to fit one release. When all fit but songs are missing, sleeve files what's there and lists the gaps. A single has to agree in sound, artist, title and length. If the sound is beyond doubt, the length may be up to eight seconds off, because the sound of a video often starts a little later than the record.

When you drop a folder in the browser, only its name arrives, as the name of the drop. sleeve reads "Album - Artist" and "Artist - Album" out of it and asks MusicBrainz about both. The name only counts if most of the files then fit that album.

## Editions

An album often exists as a European, a Japanese and an anniversary edition. If the track lists differ, the files usually fit only one. If they fit several, you choose.

Two pressings with the same tracks can't be told apart by listening, and it makes no difference to the library. sleeve takes the earliest.

If one disc has the same song in several mixes, a fingerprint can't separate them reliably. There, the name in your file has to agree with the match as well.

## Piles

Files from a recovery tool have lost their folders, and often their names. sleeve starts with the album tags that survived and the sound, then looks for the release that explains the most files at once. A song is often on an album, a best-of and a film score; the album wins when the other files belong to it too. What's left over is treated as single songs.

## Audiobooks

With a [folder for audiobooks](../guides/audiobooks.md), sleeve first looks for a label: the genre, a word like *unabridged* in the title, or the extension `.m4b`. Those never reach MusicBrainz or AcoustID.

Without a label, music comes first. Only an album that nobody could name gets the second test, which is to listen. Speech has pauses between the words, and its sound jumps between vowels and hisses. sleeve takes samples of 15 seconds from the whole album and counts how many sound like that. Of 200 albums of music, the most talkative one came to 32%, and the audiobooks began at 76%. Radio plays with a lot of music are in between or below. So from 60% on sleeve is sure, from 40% on it asks, and below that it says nothing.

## What it can't know

MusicBrainz is made by people and has gaps and mistakes. Music that isn't in there ends in the inbox, with one exception: if sleeve can ask AcoustID, and that doesn't know the album's songs either, and the tags name every song and count from the first track to the last without a gap, sleeve files it by those tags. Like everything else, you can undo that in History. sleeve trusts MusicBrainz for names, so a typo over there becomes a typo in your library.
