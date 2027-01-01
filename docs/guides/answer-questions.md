---
title: Answer questions
icon: mdi:inbox
order: 11
createTime: 2026/12/28 23:50:00
permalink: /guides/answer-questions/
---

When sleeve isn't certain, the files wait in the **Inbox**. Nothing gets lost there and nothing is urgent. Every answer can be [undone](undo.md).

![Three editions of an album side by side, with the differences to your files marked](../.vuepress/public/images/inbox-light.png#gh-light-mode-only)

![Three editions of an album side by side, with the differences to your files marked](../.vuepress/public/images/inbox-dark.png#gh-dark-mode-only)

Go through the inbox with <kbd>J</kbd> and <kbd>K</kbd>, listen with <kbd>Space</kbd>, and confirm with <kbd>↵</kbd>.

## Which edition is this?

Your files fit several editions of an album. The table compares them with your files and folds away what's the same everywhere, so you only read the differences. Pick a column with <kbd>1</kbd>, <kbd>2</kbd> or <kbd>3</kbd>.

- *not on this edition* means the song stays in the inbox if you pick this column.
- *would be listed as a gap* means the edition has a song that you don't.

Do you have the CD? Its barcode and track list settle it. If the right edition isn't there, paste its link, as described below.

## Who made this recording?

A single song without a certain match. That's mostly covers, mixes and songs without an artist, because sleeve files the rest by itself. sleeve fills in what the tags and the file name suggest. If AcoustID knows something similar, the page lists it under **What the fingerprint is closest to**, and you can pick it instead of typing.

## Is this an audiobook?

You only see this with a [folder for audiobooks](audiobooks.md). <kbd>B</kbd> moves the files there, whatever the question is.

## Does this song belong to the album?

One file doesn't fit the album that the rest of the folder belongs to. Add it as a bonus track, or file it as a single.

## Replace your copy with this one?

sleeve can't tell which copy is better, for example with a FLAC that looks like a converted MP3, or an MP3 against an Opus file. It shows both side by side, and you can listen to the new one. The copy that loses goes to the attic.

## This file is damaged. Keep it anyway?

Part of the audio is missing or can't be decoded. Listen first. Keep it if it's the only copy you have; a better one replaces it as soon as you drop it.

## Use a MusicBrainz link

If you know better than the suggestions, find the release or the recording on [musicbrainz.org](https://musicbrainz.org), press <kbd>L</kbd> and paste its address. sleeve compares it with your files and shows the result before anything happens.

MusicBrainz doesn't have your album? You can add it there, which helps the next person too, and paste the link afterwards. Or press <kbd>T</kbd> to keep the tags the files have.

With [sharing](share-matches.md) switched on, the match you make here also helps the next person who has this recording.

## Many at once

Songs from the same drop that have a suggestion for artist and title form one group, **Accept these 5 together?** Untick the ones that look wrong and accept the rest. Those you left out stay as questions of their own.

![Five recovered files with a suggestion each, to accept together](../.vuepress/public/images/pile-light.png#gh-light-mode-only)

![Five recovered files with a suggestion each, to accept together](../.vuepress/public/images/pile-dark.png#gh-dark-mode-only)

## Not worth keeping

<kbd>X</kbd> moves the files to the attic. <kbd>Z</kbd> brings the question back.

For many at once, such as the film clips in somebody's old downloads folder, press <kbd>S</kbd> or **Select several**. The queue then shows a box in front of every case, sorted by drop, and one in front of the drop itself. Each case you set aside is an entry of its own in History.

## Check all again

sleeve asks about a file once, with what it knew then. After an update that recognizes more, or after you added an album to MusicBrainz, **Check all again** looks everything in the inbox up once more. What's clear by now goes into the library, and the rest comes back as a question. MusicBrainz allows one request per second, so a full inbox takes a while.

The [reference](../reference/questions.md) lists every question with its reasons and answers.
