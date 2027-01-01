---
title: Tidy up your library
icon: mdi:music-box-multiple
order: 15
createTime: 2026/12/30 02:00:00
permalink: /guides/library/
---

**Library** shows every song you have, by artist and album. Change tags there, for one song or for hundreds, and sleeve renames files and folders to match.

![The library: artists on the left, albums in the middle, and the fields of the selected songs on the right](../.vuepress/public/images/library-light.png#gh-light-mode-only)

![The library: artists on the left, albums in the middle, and the fields of the selected songs on the right](../.vuepress/public/images/library-dark.png#gh-dark-mode-only)

## Find what needs work

The buttons above the shelf count flaws, such as **No cover** or **Artist spelled two ways**. Press one, and only those songs remain. Then select all of them, fill in the field, and they're done together.

The search looks through titles, artists, albums and years. Accents don't matter.

## Change tags

1. Click a song, or tick an album to take all of it. Shift selects a range, and <kbd>⌘</kbd> or Ctrl adds single songs.
2. Type into the fields on the right. If the songs differ in a field, it says how many values there are, and sleeve leaves them alone unless you type there.
3. Read the preview. It shows old and new values, and the folder if that changes.
4. Press the button. It says what it does, for example *Change year on 13 songs*.

sleeve writes only the fields you touched. It checks that the audio is still the same, sample for sample, before the new file takes the old one's place.

If you clear the album, the songs become singles. For the other direction, see [Singles you already have](add-music.md#singles-you-already-have).

## Move songs

Drag songs onto an album, or between two of its songs. A strip at the bottom says what letting go would do. To reach another artist, rest on the name for a moment, and their shelf opens.

You don't have to drag. Press <kbd>M</kbd> to choose the album from a list, or <kbd>P</kbd> to pick songs up and put them down somewhere else.

A song that moves to another album takes over its artist and year, and the songs behind it move back by one if they have to.

## Use a MusicBrainz link

Select the songs, press <kbd>L</kbd> and paste the address of a release. For a single song, a recording works too. sleeve puts your songs next to the track list and marks the differences. Nothing changes until you press **Use this**.

Songs whose length doesn't fit are left out at first. Tick them if you know better.

## Change a cover

**Change the cover…** takes a JPEG or PNG for the whole album. If an album has none and sleeve knows the release, it can also look in the Cover Art Archive.

## Genre, tempo and mood

sleeve can [look these up](details.md) and fill in what's missing.

## Playlists

Navidrome drops a renamed song from its playlists unless it knows the song's ID. [Connect Navidrome](navidrome.md) sets that up once.

## Take it back

Press <kbd>Z</kbd>, or undo an older change in **History**. sleeve writes the old tags and covers back and gives every file its old name.
