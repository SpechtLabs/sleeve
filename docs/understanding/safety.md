---
title: Why nothing gets lost
icon: mdi:shield-check
order: 3
createTime: 2026/12/28 23:50:00
permalink: /understanding/safety/
---

sleeve moves and rewrites files that may not exist anywhere else. These are the rules that make that acceptable.

## The audio never changes

sleeve doesn't tag the file you dropped. It makes a copy, writes tags and cover into it, then decodes both and compares every sample. If a single one differs, the copy is thrown away and you get a question.

The same check applies when a WAV becomes a FLAC, and when a CD in one file is cut into songs: put together again, the songs have to be the original.

It also applies when you change tags in the library. There, sleeve remembers the old tags instead of keeping a second copy of the song, and undo writes them back.

Lossy files are never converted, because that always costs quality.

## Either there or not

An album that's half replaced would be the worst state of all. Before sleeve moves anything, it writes the complete list of renames into its database. Then it carries them out. A rename on the same file system happens completely or not at all.

If the power fails in between, the next start finds the list and finishes it. The tests cut the power after every single rename and expect the same library each time.

That's also why the library and `.sleeve` have to share one mount: across mounts, a rename becomes a copy that can break off.

## The attic

Nothing that leaves the library is deleted. A replaced album, a second copy, something you put aside: it all goes to the attic with a note about why. Undo works from there.

There's one exception. If you drop a file whose audio is already in the library, sample for sample, sleeve doesn't keep the second copy.

## The files are the truth

Tags hold everything sleeve needs to know your library again. The database remembers history, questions and rules. Losing it is annoying, but it costs no music, and you can leave sleeve at any time: what remains is a tidy folder that every player understands.
