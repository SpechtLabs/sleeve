---
title: Decisions behind sleeve
icon: mdi:compass-outline
order: 5
createTime: 2026/12/28 22:03:16
permalink: /understanding/design/
---

sleeve began as a series of scripts that sorted one old archive: 2,581 files from CD rips, downloads and a data recovery. Doing that by hand once showed what a program would have to do.

| What the archive showed | What sleeve does |
| ----------------------- | ---------------- |
| 104 of 201 albums matched a CD to the exact sector | A complete rip goes through without a person |
| 368 files lay in one pile, and 252 of them went back into 20 albums | Files are sorted by what they are, never by where they lie |
| 125 files had no certain match | The inbox is a part of the program, not an error log |
| AcoustID named the original artist for some covers | A fingerprint alone never decides |
| 27 MP3s carried a wrong length in their header | Only decoded audio counts |
| Several editions wanted the same folder | The edition goes into the name |

Running the finished program on the same archive is still the main test. Of the 2,103 files the scripts had settled, sleeve decided 2,101 the same way, asked about the other two and got none wrong.

## One program, one container

sleeve is a Go binary with the web page inside. It calls `ffmpeg` and `fpcalc` for audio, since writing decoders again would add mistakes and no benefit. Everything else is in the binary, so there's nothing beside it to install or keep alive.

## SQLite, and files as the truth

The database holds drops, questions, rules, history and answers from MusicBrainz. The library doesn't depend on it, because the tags hold everything needed to build the index again. That's what makes a single small database acceptable, and it's why sleeve writes MusicBrainz ids into every file.

## No format folders

A library with `FLAC/` and `MP3/` on top has to move an album to another branch whenever it gets better. sleeve files by artist and album only. Players show the format anyway.

## No login

A login means passwords, sessions and a way to reset them. Tailscale already knows who you are, so sleeve reads the name it provides and compares it with a list. That's why the port must stay closed for everybody else.

## Why not beets, Picard or wrtag?

They're good, and you may be better off with them.

- [Picard](https://picard.musicbrainz.org) is the best tool for tagging by hand. It runs on your desktop and shows you every album.
- [beets](https://beets.io) can do nearly everything on the command line, once you've configured it.
- [wrtag](https://github.com/sentriz/wrtag) is close to sleeve in spirit. It works on release folders that are already on the server.

sleeve is for dropping things into a browser and walking away, including piles, single songs and worse copies of what you have.

## What it won't do

Rip CDs, play music, download anything, or manage an iPod.
