---
title: HTTP API
icon: mdi:api
order: 5
createTime: 2026/12/28 22:36:10
permalink: /reference/api/
---

Everything is JSON under `/api`, same origin, and no login code in the API itself: either sleeve's sign-in set a cookie (`/auth/login`, `/auth/callback`, `/auth/logout`), or Tailscale Serve puts the user into a header. Without a session the API answers `401`. Times are Unix seconds, lengths are seconds, sizes are bytes. An error answers with a status of 400 or more and `{"error": "a sentence for the person"}`. Actions answer `204`. Types: `internal/server/*.go`, `internal/engine/{ask,inbox,events}.go`, `internal/store/{drops,library}.go`, `internal/tags/tags.go`, `internal/music/file.go`; the JSON tags are the truth.

| Request | Meaning |
|---|---|
| `GET /api/state` | `{drops: [Drop], last?: Change, version, watched, user?, inbox, songs, atticFiles, atticBytes, gaps, shares, books, lookup?: {done, total}, searched?: {done, total}, job?: Job}`; `searched` counts the singles sleeve has looked for an album for; `lookup` counts the songs whose genre, tempo and mood sleeve has looked up, and is missing if it doesn't; `books` says that audiobooks have a folder; `shares` says that matches made by hand go to AcoustID; the newest 60 drops, newest first |
| `GET /api/events` | Server-sent events, each `data: Event`. Read `/state` (and the open page) again after `drop`, `inbox`, `library`, `gaps`, and the library after `details`; `step` carries progress and needs no request |
| `POST /api/drops` `{name, files: [{path, size}]}` | Announces an upload: `{id, have: [path]}`. Skip the paths in `have`; that's how a broken upload resumes |
| `PUT /api/drops/{id}/file?path=…` | One file as the raw body. Two or three at a time |
| `POST /api/drops/{id}/complete` | All files are there, start working |
| `POST /api/drops/{id}/retry` | Try a failed drop again |
| `POST /api/drops/{id}/attic` | Give up a failed drop or a broken upload |
| `GET /api/inbox` | `[Question]`, open ones, oldest first |
| `POST /api/inbox/{id}/compare` `{link}` | `{release?: Candidate, recording?: {id, title, artist, goes, off}}`, changes nothing |
| `POST /api/inbox/{id}/answer` | An `Answer`, see below. One question at a time, one after the other |
| `POST /api/inbox/again` | `{files}`: identifies everything in the inbox once more, except what came back from the attic and what belongs to a running drop |
| `GET /api/rules`, `DELETE /api/rules/{id}` | `[{id, pattern, artist, uses, created}]` |
| `GET /api/rules/preview?pattern=…` | `[file name]` in the inbox that the rule would take now (includes the open one) |
| `GET /api/history?before=id&q=words` | `[Change]`, newest first, up to 100. `before` is the last id you have |
| `POST /api/history/{id}/undo` | Takes a change back |
| `GET /api/attic` | `[{path, was, why, title, drop, size, created}]` |
| `POST /api/attic/restore` `{paths}` | `[{path, where: "library" \| "inbox"}]` |
| `POST /api/attic/delete` `{paths}` | `{freed}`. For good; ask first |
| `GET /api/gaps` | `{ready, unchecked, albums: [{dir, artist, album, release, year, marks: [bool], missing: [title], silent: ["DVD"], hidden}]}`. An album with only `silent` belongs to "Discs sleeve can't fill" |
| `POST /api/gaps/hide` `{release, hidden}` | |
| `GET /api/library` | `[Song]`, every song of the library: `{path, dir, tags: {title, artist, albumartist, album, year, genre, bpm, moods: [word], track, disc, …}, found?: {genre?, bpm?, moods?}, home?: {artist, album, year?, disc, track}, cover?, codec, size, duration, rate, bits?, bitrate, damaged?}`. `cover` is missing until sleeve has looked, `found` is what the file lacks and sleeve knows, and `home` is the album that a single belongs to |
| `POST /api/library/edit` `{steps: [{songs: [path], set: Fields}], try}` | Changes tags and answers with an `Effect`. All steps count as one change. With `try` it changes nothing and says what would happen |
| `POST /api/library/details` `{songs}` | Writes what `found` says into these songs while you wait, as one change. An `Effect`. For more than a few songs, start a job |
| `POST /api/library/albums` `{songs, try?}` | Moves these singles to their `home` while you wait, as one change. An `Effect`. For more than a few songs, start a job |
| `POST /api/library/artists` `{songs, try?}` | Gives the artists who share one of these songs a name of their own, and producers their own tag, as MusicBrainz lists them. No file moves. An `Effect` with `names: [{path, was, artist, artists?, albumArtists?, producers?}]` |
| `POST /api/library/job` `{kind: "details" \| "albums" \| "artists", songs}` | Does the same in the background, 50 songs per change, and answers at once with 204. It goes on after a restart. There's one job at a time, a second one gets a 409 |
| `DELETE /api/library/job` | Ends the job after the songs it's writing. A job that has ended disappears from the state |
| `POST /api/library/cover` `{songs, picture?}` | Another cover for the albums and singles of these songs. `picture` is a JPEG or PNG in base64; without it, sleeve asks the Cover Art Archive. An `Effect` |
| `POST /api/library/compare` `{songs, link}` | `{id, kind: "release" \| "recording", title, artist, year, songs: [{path, tags?, off, fits}], missing: [title]}`, changes nothing |
| `POST /api/library/link` `{songs, link, only}` | Writes what the comparison said to the songs in `only`. An `Effect` |
| `GET /api/cover?dir=…` or `?file=id`, `?track=path`, `?attic=path` | The picture, or 404 |
| `GET /api/audio?file=id` or `?track=path`, `?attic=path` | The song, with ranges, for `<audio>` |

## Drop

`{id, name, origin: "browser" | "watched folder" | "command line" | "attic", state, message?, bytes, others: {".jpg": 3}, created, finished, count: {state: n}, files, found: [Found], foundMore?, step?: Event}`

- `state`: `receiving` (upload runs or broke off), `waiting` (its turn comes later, or paused if there is a `message`), `working`, `done`, `failed` (`message` says why), `canceled`.
- `count` by file state: `shelved`, `asked` (waits in the inbox), `attic`, `known` (the library has exactly this audio already; term: "already on your shelf"), `undone`, `book` (moved to the audiobooks), `new` (still working, or stopped if the drop failed). The sum is `files`. While `receiving`, `files` is 0: use what the page itself announced.
- `found` says what the files turned out to be, at most 5 entries, the largest first; `foundMore` counts the rest. `Found` is `{state, artist?, title, album?, year?, dir?, path?, files, question?, file?: {codec, bits?, rate, bitrate, duration}}`.
  - With one file it's the song: `title` is the song's, `path` and `file` describe the copy in the library, and `album` is there if it lives in an album folder. With several files it's the album.
  - `state` is `shelved`, `known`, `attic` (the library has it in the same or better quality; `path` is that copy) or `asked` (`question` is the case in the inbox, and `title` its name).

## Job

`{kind: "details" | "albums", done, total, changed, failed?, problem?, waiting?, stopping?, finished?}`. `done` includes songs that failed or had nothing to change. `problem` is why the first song failed. `waiting` means that MusicBrainz doesn't answer and sleeve tries again in five minutes. After ten failures in a row the job ends by itself, because then it isn't about the songs.

## Event

`{kind: "drop" | "step" | "inbox" | "library" | "gaps" | "edit" | "details" | "job", drop?, state?, step?, message?, done, total}`. `step` is one of `receive`, `check`, `identify`, `shelve`. Tagging and verifying happen inside `shelve`, album by album, so there are four steps and not six. `edit` counts the songs of a running change on the Library page. `job` says that the job in the state has changed.

## Fields and Effect

`Fields` is `{title, artist, albumartist, album, year, genre, track, disc, single}`. What's missing stays as it is; an empty text or a 0 clears the field. `single: true` takes songs off their album.

`Effect` is `{songs, folders: [{from, to, songs}], paths: [[old, new]], notes: [sentence], change?}`. `songs` counts the files that get rewritten or renamed, `paths` has the ones with another name, and `change` is the entry in the history.

## Question

`{id, drop, why, title, state, created, body}` with

- `body.files`: `[{id, path, codec, error?, flags?, tags: {title, artist, album, albumArtist, track, disc, date, …}, guess: Suggestion, duration, bitrate, bits?, rate}]`
- `body.candidates`: 0 to 3 of `{release, title, artist, date, country, format, disambiguation?, ok, tracks, layout, rows: [{disc?, track?, title?, file?, seconds, off, ok, acoustic, names}]}`. A row without `file` is a track you don't have; a row without `track` is a file that found no place. `ok` counts the rows that fit.
- `body.suggestion`: `{artist, title, album?, year?, pattern?}`; `pattern` is there when the words could become a rule
- `body.existing`: `{dir, tracks: [{title, codec, disc, track, bitrate, bits?, rate, duration}]}`, the album on the shelf that this is about
- `body.book`: why this may be an audiobook, a sentence without its full stop. The heading is then "Is this an audiobook?", and `book` the main action
- `body.hits`: `[{…, score, title, artists}]` from the fingerprint, see `internal/acoustid`

`why` decides the kind of case:

| `why` | Heading | Actions that make sense |
|---|---|---|
| `uncertain`, `no-candidate` (several files) | Which edition is this? / What is this album? | `release`, `tags` with album, `discard` |
| `unknown`, `no-reliable`, `no-candidate` (one file) | Who made this recording? | `tags` (with `pattern` for a rule), `recording`, `discard` |
| `clip` | Is this only a clip? The song with this name is much longer; `hits` has it if MusicBrainz knows it | `discard`, `tags`, `recording` |
| `odd-track`, `second-file` | Does this song belong to the album? | `bonus` if `existing`, `tags`, `discard` |
| `damaged` | This file is damaged. Keep it anyway? | `release` with the candidate, `tags`, `discard` |
| `replace` | Replace your copy with this one? | `replace`, `keep-both`, `discard` (keep mine) |
| `failed` | sleeve couldn't tag this file (`files[0].error`) | `tags`, `discard` |
| `restored` | Back from the attic. Where does it go? | `tags`, `recording`, `release`, `discard` |

One-file questions of the same drop with a `suggestion` make up the "Accept these 28 together?" case. The page groups them and sends one `tags` answer per question.

## Answer

`{action, release?, recording?, artist?, title?, album?, year?, pattern?, files?: [id]}`

- `release` files the songs under `release` (an id). Files that don't fit stay in the question.
- `recording` files one song under a recording id.
- `tags` files one song as a single with `artist` and `title`, or, with `album`, all files as an album. `pattern` also saves a rule and lets it answer what else waits.
- `book` moves the files to the audiobooks. It fits every question if `books` is true in the state.
- `bonus`, `replace`, `keep-both`, `discard` need nothing else.
- `files` limits any of them to some of the files; the rest keeps waiting.

A 409 means the answer doesn't work; show its sentence.

## Change

`{id, kind: "added" | "replaced" | "filled" | "aside" | "restored" | "undo" | "edited" | "book", title, dir, evidence: [sentence], added: [Track], removed: [Track], attic: [entry], emptied: [entry], drop, undoes?, created, undone, edited?, books?, shared?: {waiting, sent, due?, sentAt?}}`; `shared` counts matches that go to AcoustID or went there, only in the history; `books` counts files that went to the audiobooks, and `dir` is then below that folder; `edited` counts songs with other tags or another cover. `undone` is the time, 0 if it still stands. `Track` is `{path, dir, album, tags: {title, artist, albumArtist, album, track, disc, date, genre, …}, file: {codec, bits, rate, bitrate, duration, …}}`. An `undo` can't be undone; everything else with `undone: 0` offers it, and a 409 or 500 says why not.
