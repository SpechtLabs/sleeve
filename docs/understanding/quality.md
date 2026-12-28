---
title: Which copy wins
icon: mdi:trophy
order: 2
createTime: 2026/12/28 23:50:00
permalink: /understanding/quality/
---

Drop an album you already have, and sleeve keeps the better copy. "Better" needs a definition, because a careless one replaces good albums with bad ones.

## The order

1. **The same audio** changes nothing, whatever the tags say. sleeve compares the decoded samples, not the files.
2. **Undamaged beats damaged.** An MP3 that plays through is worth more than a FLAC with a hole.
3. **Lossless beats lossy.**
4. Between two lossless copies, **more bits** win, then the **higher sample rate**.
5. Between two lossy copies in the same format, the **higher bit rate** wins.

On a tie, yours stays.

## When it asks

- **An MP3 against an Opus file.** Bit rates of different formats can't be compared.
- **A FLAC that was an MP3 once.** MP3 cuts off the high tones, and converting it to FLAC doesn't bring them back. sleeve looks for that edge in the spectrum. Old or quiet recordings can look the same, so it shows you what it found instead of deciding.
- **A better copy that lacks songs.** You'd lose the missing ones.

![Two copies of an album side by side, with their quality and what sleeve noticed](../.vuepress/public/images/replace-light.png#gh-light-mode-only)

![Two copies of an album side by side, with their quality and what sleeve noticed](../.vuepress/public/images/replace-dark.png#gh-dark-mode-only)

## Always the whole album

sleeve replaces an album completely or not at all, so it never ends up half MP3 and half FLAC. [Filling a gap](../guides/gaps.md) is the exception, because a song in lower quality beats no song.

Editions with other tracks aren't copies of each other. A live recording, a remaster with other lengths or a deluxe edition gets a folder of its own.

A single follows the same order. If an album on your shelf has the song in the same or better quality, the single you drop goes to the attic. If the single is better, both stay, because an album never gives up one of its songs.
