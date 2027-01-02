---
title: Add music
icon: mdi:music-note-plus
order: 10
createTime: 2026/12/28 23:50:00
permalink: /guides/add-music/
---

There's no switch for what you're dropping. sleeve looks at the files and works out whether they're an album, single songs or a pile.

## In the browser

Drag a folder or files anywhere onto the page, or press <kbd>O</kbd> to choose files. Keep the page open until the upload is through; the rest happens on the server.

If the connection breaks, drop the same folder again. Files that arrived already aren't sent twice.

## From rip software

Let your ripper write into sleeve's watched folder, `.sleeve/drop` next to the library. sleeve takes a folder from there once nothing in it has changed for a minute.

The watched folder is also the way for anything that can copy files but can't open a web page.

## A ripped CD

Rip to FLAC, one file per song, and drop the folder. Don't trim silence and don't normalise: sleeve recognises an untouched rip by the exact lengths of its songs, and that's the strongest proof there is.

For an album on several discs, one folder per disc helps (`CD 1`, `CD 2`), but a flat folder works as well.

## A CD in a single file

Drop the FLAC, WavPack, APE or WAV together with its `.cue` file. sleeve cuts it into songs and proves that the songs add up to the original, sample by sample. Without a cue sheet, or from a lossy file, it doesn't cut.

## A single song

Drop it. sleeve looks up which album the song comes from and files it there, even if it's the only song of that album you have. The artist's own studio album wins over an EP, a soundtrack and a best-of. If you own an edition of the album already, the song joins that one.

A song that never was on an album is filed under `Artist/Singles/`. That's also where songs go that only appear on samplers of other artists.

Names don't have to be tidy. sleeve reads `Lanterns - Odile Marow (Official Video).mp3` in both directions, forgives a typo, and files the song without asking if the artist, the title and the length fit a song it finds. MusicBrainz is overloaded at times; [a second catalogue](../reference/settings.md#itunes) helps with that.

A file that lasts less than 60% of the song MusicBrainz or your library knows becomes a question. Artists put teasers of 30 seconds on YouTube, and those shouldn't end up between your songs.

## Songs by several artists

"Odile Marrow & Bo Lind" stays one song with the line you know, but sleeve also names both artists on their own. Navidrome and other servers that read these tags then show it under Odile Marrow and under Bo Lind. A name is only taken apart if MusicBrainz lists the artists one by one, so a band called "Bo & the Lanterns" stays whole. Producers move from the artist to a tag of their own.

New songs get this right away. For songs that are in the library already, start the [job `artists`](../reference/api.md).

## Singles you already have

Once it has nothing else to do, sleeve goes through the singles in your library and looks for their albums. The Library page then offers to move them. Nothing moves until you say so, playlists and ratings stay with the songs, and [undo](undo.md) takes it back. More than 25 singles move in the background, so you can close the page.

## The audio of a video

Drop the video. sleeve takes the audio track as it is, without converting it, and puts the video into the attic.

A video often has an intro, so sleeve accepts a length that's up to 45 seconds off when everything else fits. A cover from YouTube rarely has a match on MusicBrainz, so expect a question. In the file name of a cover, the performer is the artist: `Harbour Static - Lanterns (Wren Okafor vocal cover)` becomes *Lanterns* by Wren Okafor. If you collect covers by the same person, [make a rule](rules.md).

YouTube's own copies of a label's songs are different, because there the label wrote the names. Their description starts with "Provided to YouTube by", and [lathe](https://github.com/SpechtLabs/lathe) keeps that line in the song's comment. If no catalogue has such a song, sleeve files it under the label's names, on the album that the label names. The number of the track may be missing then.

## A pile of recovered files

Recovery tools return files without folders, and often without names. Drop all of them at once, because sleeve looks for the album that explains the most files, and it can't see that if they come one by one.

An [AcoustID key](../reference/settings.md#services) matters here: without names and tags, the sound is all there is. Wrong extensions don't matter, since sleeve looks at the content.

Expect a stack of questions at the end. Suggestions from the same pile are grouped, so you can [accept them together](answer-questions.md#many-at-once).

## See what a file turned out to be

Under the name of a drop, sleeve shows what it found: cover, artist, title, and the album it's on. You see this for music that was on your shelf already, too, so you can drop a file called `untitled (3).mp3` just to learn what it is. For a single song there's also the quality of the copy in your library, and a button that plays 20 seconds of it.

## What the sum means

Every drop shows where its files are, and the numbers always add up:

| Word | Meaning |
| ---- | ------- |
| shelved | In the library |
| waiting for you | In the inbox, with a question |
| already on your shelf | The library has exactly this audio, so there was nothing to keep |
| in the attic | A worse copy, a second copy, or something you put aside |

Images, logs and other files that aren't music never get opened as audio. A picture next to the songs may become the cover. All of them end up in the attic.
