---
title: How sleeve decides
icon: mdi:scale-balance
createTime: 2026/10/05 12:00:00
permalink: /understanding/overview/
---

## What counts as evidence

sleeve looks for the strongest proof first.

1. **The disc layout.** An untouched CD rip has exactly the track lengths of the CD, down to 1/75 of a second. If MusicBrainz knows that layout and the title agrees, there's little left to doubt.
2. **The sound.** AcoustID recognizes recordings by fingerprint. People send in wrong tags, so one fingerprint often belongs to several mixes. If a disc has the song in several mixes and your file names another one than the match, sleeve asks.
3. **Names and lengths.** A title has to be the same version, live or studio, and the length may differ by a few seconds at most.

An album goes in by itself when all of its files fit one release. If the evidence stops short of that, you get a question with up to three candidates.

## What happens to a file

The dropped file isn't touched. sleeve makes a copy, writes tags and cover into the copy, decodes both, and compares every sample. Then it writes down which files will move where, and moves them. After a power cut it reads that note and finishes.

Lossless formats that hold tags poorly, such as WAV or APE, become FLAC. Lossy files are never converted.

## Which copy wins

- The same audio again changes nothing.
- Lossless beats lossy. Between two lossless copies the one with more bits and then the higher sample rate wins, and between two of the same lossy format the higher bit rate.
- An undamaged copy beats a damaged one.
- An album is replaced as a whole, and only by a copy that has every song.
- A FLAC that was made from an MP3 isn't lossless, whatever it says. sleeve looks at the spectrum and asks you.

Replaced copies stay in the attic until you delete them there.
