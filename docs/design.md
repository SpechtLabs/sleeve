---
title: Design
createTime: 2026/12/28 22:03:16
permalink: /understanding/design/
---

Status: draft for review, nothing is built. Decisions are marked D1 to D18. Facts I haven't confirmed are marked S1 to S8 and listed under [Open facts](#open-facts), each with the test that settles it. "sleeve" is a working title.

## Goal

You rip a CD, drop the folder into a web page, and the album shows up in Jellyfin with correct tags, a cover and a clean path. You only hear from sleeve when it isn't sure.

The same page takes a single file, such as the audio of a YouTube cover, and a flat pile of files whose folders got lost, as data recovery tools leave them.

In scope: import of albums, single files and flat piles, identification, tagging, covers, duplicates, replacing worse copies, and an undo for all of it.

Out of scope: ripping, playback, downloading music, and the iPod library. The iPod tool stays a separate Mac program that reads the finished library.

## What the manual run taught us

The rules below come from sorting an old archive of 2,581 audio files with scripts. sleeve has to reproduce that result.

| Observation | Consequence for sleeve |
|---|---|
| 104 of 201 albums matched a CD's layout to the exact sector | A complete lossless rip can go through without a human |
| 368 files lay in one flat pile without folders. 252 of them went back into 20 known albums | Sort files by what they are, never by where they lie (D15) |
| 125 files had no certain match, mostly covers, video rips and unlisted compilations | An inbox is part of the product (D5) |
| AcoustID names the original artist for some cover versions | A fingerprint alone never decides; artist, title, version and length must agree |
| 27 MP3s carried a wrong length in their header | Trust decoded audio over headers |
| One MusicBrainz release had a first release date a year too early | Compare dates across the whole release group and flag outliers |
| Several editions of one album wanted the same folder | The edition goes into album tag and folder name |

## Why not an existing tool

[wrtag](https://github.com/sentriz/wrtag) comes closest: Go, MusicBrainz, a web queue that asks when a match isn't perfect. It takes a path on the server, and its documentation mentions neither browser uploads nor matching by disc layout or fingerprint. It also doesn't describe checking the audio or comparing the quality of two copies. [beets-flask](https://github.com/metasauce/beets-flask) puts a web page on beets, which means Python.

Try wrtag on a few rips before starting M1. For CD rips alone it may be good enough. It works on release folders, though, so single files and flat piles would still need something else.

wrtag is GPL-3.0 and sleeve would be Apache-2.0 like the other SpechtLabs projects, so none of its code can be copied. The tag library [go-taglib](https://github.com/sentriz/go-taglib) is LGPL-2.1 and fine as a dependency.

## Architecture

One Go binary, one container (D1). It calls `ffmpeg`, `flac` and `fpcalc` as child processes, because reimplementing decoders and Chromaprint would add risk and no benefit.

```mermaid
flowchart LR
  B[Browser: drop a folder] --> I[Incoming]
  W[Watched folder: ripping software] --> I
  I --> C[Check] --> M[Identify]
  M -- certain --> T[Tag and cover]
  M -- unsure --> Q[Inbox] --> T
  T --> V[Verify] --> P{Already there?}
  P -- no --> L[(Library)]
  P -- yes, new copy is better --> L
  P -- yes, not better --> A[(Attic)]
  L --> J[Jellyfin scan]
```

| Part | Choice |
|---|---|
| State | SQLite in the container's data directory (D2) |
| Web UI | Static Next.js export embedded in the binary, the same stack as ai-gateway (D3) |
| Progress | Server-sent events |
| Tags | go-taglib, no cgo |
| Metadata | MusicBrainz at one request per second, AcoustID with its own API key, Cover Art Archive |

**D2, what's the truth?** The files are. Tags hold everything needed to rebuild the database by scanning the library. SQLite holds jobs, evidence, your decisions, the undo journal and cached API answers. Losing it costs history, never music.

## What you can drop

| Drop | Example | How sleeve treats it |
|---|---|---|
| Album folder | A ripped CD | The folder is one album until the evidence says otherwise |
| Single file | The audio of a MAPHRA cover from YouTube | Looks for the recording, then files it as a single |
| Flat pile | 368 recovered files called `06 Track 6 (1).mp3` and the like | Sorts the pile into albums and singles first |

sleeve decides which one it has; there's no switch to set. A dropped folder tree can hold all three.

It recognises audio by content, since recovery tools lose file extensions too. From a video file it takes the audio track as it is, without converting it. Files that are neither audio nor a cover aren't opened, only counted and reported (D16).

### Sorting a flat pile

1. Fingerprint every file and remove second copies. Same audio twice, as in `song.mp3` and `song (1).mp3`, leaves the better file.
2. Group files that share an album tag. Look up the rest by fingerprint.
3. Search for the release that explains the most files at once. A song is often on the album, on a best-of and on a sampler; the album wins if the other files belong to it too.
4. Give every group to the normal identification below, and repeat step 3 with whatever is left.
5. Treat the remainder as single files.

Recovered files need extra suspicion. A name like `Track 6` proves nothing, a tag can belong to a different song, and a file can have a hole in the middle although its size looks right. The check in step 2 of the pipeline covers damage; names and tags only count when the fingerprint or the length agrees.

A pile rarely holds complete albums. If every file that's there fits the release, sleeve imports the album and lists the missing tracks (D17). Drop a missing track later and it fills the gap, even in another format, because an album with one MP3 in it beats an album without the song.

### Single files

| Evidence | Result |
|---|---|
| Fingerprint, artist, title and length agree on one recording | `Artist/Singles/Title`, with MusicBrainz IDs |
| The song fills a gap in an album you have | Goes into that album |
| MusicBrainz doesn't know the recording | Inbox, with artist and title suggested from tags and file name |

In a cover's file name, the performer is the artist. `Bad Omens - Specter (MAPHRA Vocal Cover)` becomes *Specter* by Maphra. MusicBrainz knew 8 of the archive's 9 MAPHRA files; the ninth is the kind that lands in the inbox.

So that you don't answer the same question for every new cover, the inbox can turn a decision into a rule: "file names ending in `(MAPHRA Vocal Cover)`: artist Maphra, title is the part after the dash" (D18). From then on such files go through on their own, unless a fingerprint contradicts the rule. A pile's inbox entries can be accepted together.

## Pipeline

Every step is a job state in SQLite. After a crash or restart, a job continues at the step it was in.

1. **Receive.** The browser first sends the list of files, then the files, and can resume after a dropped connection. A watched folder counts as complete once nothing in it has changed for 60 seconds.
2. **Check.** Decode every file, record errors and the MD5 of the samples, and compare the length header with the real length. Test lossless files for the sharp treble cut-off that MP3 encoding leaves behind.
3. **Group and identify.** See above for piles and single files, below for albums.
4. **Tag and cover.** Work on a copy. Remove leftover tag formats, write one clean set.
5. **Verify.** Decode the copy again. If its samples differ from step 2, the job fails and the library stays as it was.
6. **Place.** Compare with what's there, move the album in, tell Jellyfin.

### Identification

sleeve tries the strongest evidence first and stops as soon as it's certain.

| Evidence | Result |
|---|---|
| Disc layout (sample counts, cue sheet or rip log) equals a MusicBrainz disc, and the titles don't contradict it | Import |
| Every track fits one release by fingerprint, length and title, with the track count equal | Import |
| Several editions fit equally well, with different track lists | Inbox |
| Every file fits one release, but tracks are missing | Import and list the gaps. Inbox if several releases would explain the files |
| Some tracks don't fit | Inbox |
| Nothing found | Inbox, with the existing tags as a suggestion |

Identical pressings of the same CD can't be told apart from the audio. sleeve picks the earliest one and moves on, since the tracks are the same.

**D5, never guess.** An uncertain album waits in the inbox. It doesn't enter the library with a "probably" on it.

### Which copy wins

The highest quality wins (D6). That needs a definition, because a careless one could replace a good album with a worse one:

1. sleeve replaces whole albums, never single tracks, so upgrading can't leave an album half MP3 and half FLAC. Filling a gap is the one exception.
2. Both copies must be the same album with the same recordings. A live version, a remaster or an edition with other tracks gets its own folder.
3. The new copy must be undamaged and contain every track the old one has. If it lacks one, it goes to the inbox.
4. Lossless beats lossy. Between two lossless copies, higher bit depth wins, then sample rate. Between two lossy ones, bitrate decides within a codec; different codecs go to the inbox.
5. A lossless copy with an MP3-like cut-off never wins on its own. It might be a converted MP3, so you decide.
6. On a tie, the existing copy stays.
7. For singles, the same rules apply per song. If a new album contains a song you had as a single, and it's the same recording in equal or better quality, the single moves to the attic.

The loser moves to the attic and stays there until you clear it. sleeve never deletes audio by itself (D7).

## Library layout

```text
Album Artist/Album (Year)/01 - Title.flac
Album Artist/Album [Edition] (Year)/1-01 - Title.flac
Album Artist/Singles/Title.mp3
```

**D8, no format folders.** With top folders like `FLAC/` and `MP3/`, an album would have to move to another branch whenever it gets better. Jellyfin shows the codec anyway.

The naming and tagging rules stay as they are today: the original release year, one album artist per album, guests only in the track artist, NFC names without characters that SMB rejects, and MusicBrainz IDs in every matched file.

## Safe moves on the NAS

Moving an album should be a rename, which either happens or doesn't. On the NAS that takes some care: a rename fails between two Synology shared folders, and also between two Docker mounts even when both point to the same share.

So the container mounts the media share once, and incoming files, the attic and the library all live below that single mount (D9):

```text
/media/Music/                  library, read by Jellyfin
/media/.sleeve/incoming/
/media/.sleeve/work/
/media/.sleeve/attic/
```

Replacing an album takes two renames, old one out and new one in. sleeve writes its intention to SQLite first, and finishes or reverses it at the next start.

## Web page

| Page | Shows |
|---|---|
| Drop | Drop zone, running jobs with their current step |
| Inbox | Up to three candidates next to your files, track by track, with the differences marked. Actions: choose, paste a MusicBrainz link, keep the existing tags, discard to the attic |
| History | Every import with its evidence, and an undo button |
| Attic | Replaced and discarded copies, with their size and a button to clear them |

## Deployment

- **Target:** Synology DS923+, x86-64, Container Manager. A dual-core machine, so two decoding workers by default.
- **Image:** `linux/amd64` on GHCR. The project starts from go-project-template, which brings CI, releases and Renovate.
- **Compose file:** lives in the homelab repository under `nas/sleeve/`, like the other NAS projects.
- **Access:** the service listens on localhost and Tailscale Serve publishes it. Serve passes the signed-in user in a header, so sleeve needs a list of allowed users and no passwords (D10).
- **File owner:** the container runs as the user that owns the media share, never as root.
- **Backup:** a nightly copy of the SQLite file.

## Privacy

The repository is public (D11). Test data from the real archive, meaning file names, fingerprints and match lists, stays on the Mac and out of git. CI tests use short synthetic audio files and recorded MusicBrainz answers.

## Testing

### End to end: the archive again

The main test repeats the whole manual run (D12). sleeve gets the original archive, untouched and mounted read-only, and has to build the library that took a series of scripts and many decisions the first time.

The manual result is frozen as an answer key with one entry per source file: outcome, path, tags, checksum of the samples, and who settled it.

| Settled by | Files | sleeve passes when it |
|---|---|---|
| Script, without help | 2,103 | reaches the same result on its own |
| A person | 478 | asks, or reaches the same result on its own |

The test runs in three steps:

1. **Import.** Upload the archive through the web interface's API into the real container with an empty library, just as a browser would.
2. **Answer.** A script answers the inbox with the recorded decisions. It also confirms that no question is missing an answer.
3. **Compare.** Check the finished library against the answer key and against the source.

| Difference | Verdict |
|---|---|
| A file is lost, or its samples changed | Fail |
| Wrong recording, wrong album, or a different recording thrown out as a duplicate | Fail |
| sleeve guessed where the manual run needed a person, and got it wrong | Fail |
| Another pressing with the same track list | Pass, listed |
| A question about a file the script settled without help | Pass, but counted. More than 5% of those 2,103 files is a fail |
| Path or tag differs | Fail, unless it's on the list of intended changes |

The manual result isn't perfect either. Where sleeve finds something better, a person checks it and corrects the answer key, with the reason written next to it. The key never changes just to make a test green.

Every run uses the recorded MusicBrainz and AcoustID answers, so the result doesn't depend on today's database. Before a release, one more run asks the live services. sleeve may request something the manual run never did; such requests go to the live service once and are added to the recording.

Two more checks belong to the same test. Dropping the whole archive a second time must change nothing, and killing the container at random moments during the import must lead to the same library after a restart.

The archive and its answer key are private and too large for CI, so this test runs on the Mac before every release. A small synthetic archive with the same kinds of problems runs in CI on every pull request.

### Scramble test

For piles there's a scramble test: take copies of 20 finished albums, strip folders, names and tags, mix in second copies and a few damaged files, and drop everything at once. Because the right answer is known, every file can be checked. A second run without fingerprint matches for some files shows whether sleeve asks instead of guessing.

## Milestones

| | Delivers | Done when |
|---|---|---|
| M0 | Answers to the open facts | S1 to S8 are settled |
| M1 | `sleeve import <folder>` on the command line for album folders | Ten albums import correctly |
| M2 | Single files and flat piles, all formats | The scramble test passes |
| M3 | First archive run, through the command line | Steps 1 and 3 pass, with inbox cases only listed |
| M4 | Server, queue, drop page, watched folder | A CD rip and a single file go from browser to library |
| M5 | Inbox with rules and bulk accept, history and undo | The end-to-end test passes, answers included, except for the APE image |
| M6 | Replacing worse copies, attic | An MP3 album gives way to its FLAC rip, and undo brings it back |
| M7 | NAS deployment, Jellyfin scan | It has run on the NAS for two weeks |
| M8 | Disc images with cue sheets | The archive's one APE image splits without changing a sample, and the end-to-end test passes in full |

M1 to M3 come before any web page on purpose (D13). If identification isn't reliable, the web page has nothing worth showing.

## Decisions

| | Decision | Status |
|---|---|---|
| D1 | Own service in Go, one binary and one container | Proposed |
| D2 | SQLite for state; the files' tags are the truth | Proposed |
| D3 | Web UI as a static Next.js export inside the binary | Proposed |
| D4 | Decoding and fingerprints through `ffmpeg`, `flac` and `fpcalc` | Proposed |
| D5 | Uncertain albums wait in the inbox | Proposed |
| D6 | The highest quality wins, by the seven rules above | Principle settled, rules proposed |
| D7 | sleeve never deletes audio by itself | Proposed |
| D8 | No format folders | Settled, and the current library is already migrated |
| D9 | One mount for library, incoming files and attic | Proposed |
| D10 | Sign-in through Tailscale Serve | Proposed |
| D11 | Public GitHub repository, no personal data in it | Repository settled, data rule proposed |
| D12 | Repeating the manual run on the archive is the end-to-end test | Settled, pass rules proposed |
| D13 | Command line first, web page second | Proposed |
| D14 | The iPod tool is separate | Settled |
| D15 | Album folders, single files and flat piles all work, without a switch | Settled |
| D16 | Audio is recognised by content; other files are counted, never opened | Proposed |
| D17 | Incomplete albums are imported with a list of gaps, and later files fill them | Proposed |
| D18 | An inbox decision can become a rule | Proposed |

## Open facts

| | Question | Test |
|---|---|---|
| S1 | Does go-taglib write all our tags and covers without touching the audio, and can it remove APE and ID3v1 leftovers? | Round trip over copies of every MP3, FLAC and Opus file, compare sample MD5s |
| S2 | Can it write ID3v2.3, as the library uses now? If not, is ID3v2.4 fine for Jellyfin? | Write one album, read it in Jellyfin |
| S3 | How long does an album take on the NAS? | Decode and fingerprint one CD there |
| S4 | Does Jellyfin ignore `.sleeve`? | Put an album in it and scan |
| S5 | Which Jellyfin API call scans a single folder? | Try it against the running server |
| S6 | Do renames work within the single mount on DSM? | Rename a folder from inside a container |
| S7 | Is the project small enough for AcoustID's free tier and its terms? | Read the terms, register a key |
| S8 | Can fingerprints alone rebuild albums when a pile has lost its tags? | Early version of the scramble test with the archive's cached fingerprints |
