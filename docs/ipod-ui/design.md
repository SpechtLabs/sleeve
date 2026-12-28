---
title: iPod app interface
createTime: 2026/12/28 22:31:21
permalink: /understanding/ipod-interface/
---

Status: proposal. A Mac app in Swift and SwiftUI for macOS 26. It reads the library sleeve keeps (FLAC, MP3, Opus, AAC, ALAC) and puts a chosen part of it on an iPod classic, converting as it copies: FLAC to Apple Lossless, Opus to AAC, MP3 and AAC as they are. A picture of the window states is in [prototype/index.html](prototype/index.html). It's a mock drawn in HTML; the app uses system controls.

This document assumes the app writes to the iPod itself. The fallback, in which it fills a folder that Finder syncs, is described [at the end](#fallback-a-folder-for-finder) and changes little.

## The name

| Name | For | Against |
|---|---|---|
| **crate** (pick) | A DJ packs a crate for the gig from the collection at home: a finite selection for one outing. That's the app. It gives honest words for the interface (what's in the crate, what stays home) and it sits next to "sleeve" on the same shelf | An iPhone player called [Crates](https://apps.apple.com/us/app/crates/id1462166951) exists, plus several DJ tools with "crate" in the name. Fine for a personal tool, a problem if it's ever distributed |
| dub | "Dubbing" is copying a recording from one medium to another, which is what the app does to every track. Three letters. No Mac music app with exactly this name turned up | Says nothing about choosing. `dub` is also the D language's package manager |
| jacket | The outer cover a sleeve goes into; a jacket also has pockets | The link to "portable" is a stretch, and there's a playlist cover app called Jacket |

No Apple trademark appears in any of them. Interface text says "iPod" only to name the device, as Finder does.

## Two ideas, and everything else is standard

**1. The bar shows the iPod after the next sync, not the iPod now.** iTunes had this right: Apple's guide says its bar "shows how much space will remain on your device after you sync". crate goes one step further and splits the bar by what will happen instead of by media type, since everything here is audio anyway:

```text
[ stays 58.3 GB ████████████████][//][ adds 4.8 ▓▓▓][other][            free 84.9 GB            ]
                                  └ will be removed, hatched
```

Tick an album and the orange segment grows before anything is copied. Tick too much and a red hatched segment runs past the end, with the overshoot in words. The bar is a `safeAreaBar` at the bottom of the window and it's there in every state.

**2. One list is the plan, the progress and the record.** The Changes view lists what the next sync will do, grouped as Add, Remove and Update, and every line says why ("You ticked it", "Better copy in the library: MP3 became FLAC", "Smaller edition"). Press Sync and the same list fills with ticks. Afterwards it's the log, headed by a count that adds up, the same device sleeve uses:

```text
160 tracks = 147 added + 12 removed + 1 failed
```

Transmit's sync sheet has a "Simulate" button for a dry run; here the dry run is simply the screen you're looking at.

Orange means "this will change at the next sync" and nothing else. It's the app's accent colour (asset `AccentColor`: `#D94F00` light, `#FF8A47` dark), so the Sync button, the Changes badge and the plus and minus marks share it.

## Principles

1. **Read-only at home.** crate never writes to the library folder. The first-run text says so.
2. **Nothing surprising on the iPod.** No track leaves the iPod without appearing in Changes first. Music crate didn't put there is left alone unless you say otherwise.
3. **Stopping is always safe.** A track is either fully on the iPod and in its database, or not there. The interface says this while syncing, where the worry is.
4. **Native first.** Sidebar, table, toolbar, inspector, alerts and menus are the system's. Liquid Glass belongs to the toolbar and sidebar; the HIG says not to use it in the content layer, so the table and the bar's background are plain.
5. **Say the format out loud.** Each album shows what it is at home and what it becomes on the iPod.

## Research that shaped decisions

| Source | What it says | What we did |
|---|---|---|
| Apple, [iTunes user guide: sync](https://support.apple.com/guide/itunes/itns5ecc4d98/mac) | The bar shows the space left after you sync; sync covers "your entire library or only selected items" | Idea 1. Selection by ticks |
| Apple, [Finder sync](https://support.apple.com/guide/mac-help/mchlde9a31f1/mac) and [storage bar](https://support.apple.com/en-us/108429) | "Selected artists, albums, genres, and playlists"; hover the bar to see each type's share; click Eject before disconnecting | Outline of artists and albums with checkboxes. Hovering a segment shows its tracks and size. Eject in the toolbar |
| OSXDaily on the [erase and sync dialog](https://osxdaily.com/2015/11/01/what-erase-iphone-and-sync-with-itunes-library-message-means-and-does) | The old dialog offered Cancel or "Erase and Sync" for a device tied to another library | Too blunt. Ours offers to add alongside, leave alone, or erase, in that order |
| Apple, [iPod: eject before disconnecting](https://support.apple.com/en-us/101370) | The iPod shows "Do not disconnect" while mounted | The window tells you the same thing in the subtitle and says when it's safe |
| Apple, [iPod classic technical specifications](https://support.apple.com/en-ca/112601) | Plays AAC, MP3, Apple Lossless, AIFF, WAV. "Actual formatted capacity less" than 160 GB | Conversion table below. Capacity is read from the device, never assumed |
| Panic, [Transmit synchronize](https://help.panic.com/transmit/transmit5/synchronize/) | "Simulate" runs a dry run and lists what would be transferred or deleted | Idea 2 |
| Apple HIG, [Materials](https://developer.apple.com/design/human-interface-guidelines/materials), [Sidebars](https://developer.apple.com/design/human-interface-guidelines/sidebars), [Toolbars](https://developer.apple.com/design/human-interface-guidelines/toolbars) | No Liquid Glass in the content layer; nothing critical at the bottom of a sidebar; one prominent action at the trailing edge | Device state is in the window subtitle, not the sidebar foot. Sync is the one prominent button |
| Apple HIG, [Alerts](https://developer.apple.com/design/human-interface-guidelines/alerts) | No alerts for common, undoable actions; buttons name the action; Cancel is never the default for a destructive choice someone asked for | Three alerts in the whole app, listed below |
| Apple HIG, [Progress indicators](https://developer.apple.com/design/human-interface-guidelines/progress-indicators) | Prefer determinate progress; offer a way to stop | Track count, time left, "Stop after this track" |
| Swinsian [FAQ](https://swinsian.com/support/faq) | Supports classic iPods by copying to the device and keeps the Mac awake while it does | crate holds a sleep assertion during sync and says "Your Mac stays awake until this is done" |
| digitaldjtips, [packing a crate](https://www.digitaldjtips.com/rock-the-dancefloor/how-to-pack-the-perfect-dj-set/) | A crate is what you pack for one gig, in preference to the whole collection | The name and "stays home" |

Apple's developer pages for HIG and SwiftUI were read from their JSON; the API names below (`safeAreaBar`, `ToolbarSpacer`, `DisclosureTableRow`, `Toggle(sources:isOn:)`) were confirmed there for macOS 26. The iPod's formatted capacity (people report about 148 GB) and its limits on sample rate and bit depth are not on Apple's page and need a test on the device.

## What we rejected

| Idea | Why not |
|---|---|
| A wizard: choose, review, sync | Three screens for what one window shows at once |
| Drag albums onto an iPod icon | Dragging 190 albums is work; ticks are a state you can read |
| Capacity bar by format (FLAC, MP3) | True but useless. "What will change" is the question before a sync |
| A drawing of the iPod with a live screen | Charming for a day. One small outline in the "not connected" state is enough |
| A custom dark skin with glass panels everywhere | The HIG says glass is for controls. A skinned window stops feeling like a Mac app |
| Smart playlists and rules ("everything rated 4 or more") | The library has no ratings. Ticks per artist, album and edition cover the need |
| A modal progress sheet during sync | It would hide the list that explains what's going on |
| Asking "Are you sure?" before each sync | The Changes list is the review. Sync says how many changes it will make on the button itself |

## Windows and structure

One main window (`WindowGroup` with a single window, id `main`), a Settings window (`Settings` scene) and no document model.

```swift
NavigationSplitView {
    Sidebar()                       // List(selection:) with .listStyle(.sidebar)
} detail: {
    Detail()                        // Selection, Changes or Past syncs
        .safeAreaBar(edge: .bottom) { CapacityBar() }
        .inspector(isPresented: $showInspector) { AlbumInspector() }
}
.navigationTitle(view.title)
.navigationSubtitle(device.statusLine)
```

Minimum window size 860 by 520, default 1,080 by 680. The sidebar is 200 to 240 pt and can be hidden. The window restores its size, sidebar state and selected view.

### Sidebar

Two sections, at most two levels (HIG).

| Section | Row | SF Symbol | Badge |
|---|---|---|---|
| The iPod's name, e.g. "Marlow's iPod" (or "No iPod") | Selection | `checklist` | |
| | Changes | `plusminus` | number of changes, tinted with the accent |
| | Past syncs | `clock.arrow.circlepath` | |
| Library | Artists | `music.microphone` | count |
| | Albums | `square.stack` | count |
| | Singles | `music.note` | count |

The Library rows filter the Selection table (by artist outline, flat album list, or singles only); they aren't separate screens.

### Toolbar

Leading: the sidebar toggle (system). Centre: nothing. Trailing, in order: search field (`.searchable`, placement `.toolbar`, prompt "Search artists and albums"), `ToolbarSpacer(.fixed)`, Eject (`eject`, label "Eject"), Sync (`.buttonStyle(.glassProminent)`, symbol `arrow.triangle.2.circlepath`, label "Sync 14 changes"), `ToolbarSpacer(.fixed)`, inspector toggle (`sidebar.trailing`).

No custom toolbar background. The table scrolls under the toolbar with the system scroll edge effect.

The Sync button's label is its state:

| State | Label | Enabled |
|---|---|---|
| Changes waiting | "Sync 14 changes" | yes |
| Nothing to do | "Up to date" | no |
| Syncing | "Stop after this track" (plain glass style, not prominent) | yes |
| Stopping | "Stopping…" | no |
| No iPod | "Sync" | no |
| Over capacity | "Sync" | no, help tag "9.0 GB too much. Untick something first." |

### Menus

| Menu | Item | Shortcut |
|---|---|---|
| crate | Settings… | ⌘, |
| File | Choose Library Folder… | ⇧⌘O |
| | Rescan Library | ⌘R |
| Edit | Undo Tick Changes / Redo | ⌘Z / ⇧⌘Z |
| | Tick All, Untick All | ⌘A then Space; menu items without shortcuts |
| View | Selection, Changes, Past Syncs | ⌘1, ⌘2, ⌘3 |
| | Show Inspector | ⌥⌘I |
| | Show Only Ticked | ⌥⌘T |
| iPod | Sync Now | ⌥⌘S |
| | Stop After This Track | ⌘. |
| | Eject | ⌘E |
| | Show iPod in Finder | |
| | Forget This iPod… | |

Undo covers ticks only, named as the HIG asks ("Undo Untick Vesper Lanes"). A finished sync isn't undone with ⌘Z; you reverse it by changing ticks and syncing again.

In the table, Space toggles the tick of the selected rows, arrow keys move and open disclosure, and Return opens the inspector.

## Screens and states

### First run

A single centred `ContentUnavailableView`-style panel in the main window, no sidebar yet.

```text
┌──────────────────────────────────────────────────────────────┐
│ ● ● ●                                                        │
│                                                              │
│                Where does your music live?                   │
│                                                              │
│      Pick the folder sleeve keeps tidy, usually Music on     │
│      your NAS. crate only reads it and never changes a       │
│      file there.                                             │
│                                                              │
│                 [ Choose library folder… ]                   │
│                                                              │
│             You can change this later in Settings.           │
└──────────────────────────────────────────────────────────────┘
```

The button opens `fileImporter` for a folder; the app stores a security-scoped bookmark. Then it scans:

```text
│                  Reading your library                        │
│        ━━━━━━━━━━━━━━━━━━━──────────  1,412 of 2,565 tracks  │
│        Tags only. Nothing is copied or changed.              │
```

When the scan ends the normal window appears with everything ticked except smaller editions, and a one-time note above the table: "Everything is ticked to start with, except smaller editions of albums you have in a fuller one. Untick what should stay home."

If the folder holds no audio: "No music found in that folder. Pick the folder that contains the artist folders." with "Choose another folder…".

### Selection (the main view)

A `Table` with `DisclosureTableRow`: artists, then albums and "Singles", then editions when an album has more than one.

```text
┌─────────────┬──────────────────────────────────────────────────────────────────────────┐
│ ● ● ●       │ Selection                              [Search    ] [⏏ Eject] [Sync 14 changes] [▯]
│ MARLOW'S    │ Marlow's iPod, connected. Last synced 3 days ago.                        │
│ IPOD        ├───┬───┬──────────────────────────────┬──────┬──────────────┬─────────────────┬────────┤
│ ▸Selection  │   │   │ Name                         │Tracks│In the library│On the iPod as   │   Size │
│  Changes 14 │   │ ☑ │ ▸ Harbour Static             │  31  │              │                 │ 412 MB │
│  Past syncs │   │ ☐ │ ▸ Kiln & Tide                │  10  │              │                 │   0 MB │
│             │ + │ ☑ │ ▾ Odile Marrow               │  16  │              │                 │ 518 MB │
│ Library     │ + │ ☑ │     Glasshouse Weather (2019)│  14  │FLAC, 24 bit  │Apple Lossless,  │ 498 MB │
│  Artists 61 │   │   │                              │      │              │16 bit           │        │
│  Albums 191 │   │ ☑ │     Singles                  │   2  │MP3           │MP3, as it is    │  20 MB │
│  Singles 147│ − │ ▣ │ ▾ Vesper Lanes               │  26  │              │                 │ 431 MB │
│             │   │ ☑ │     Salt Year (Japan edition)│  14  │FLAC, 16 bit  │Apple Lossless   │ 431 MB │
│             │ − │ ☐ │     Salt Year (2009)         │  12  │FLAC, 16 bit  │stays home       │   0 MB │
│             │   │   │       all 12 tracks are on the Japan edition                         │
│             ├───┴───┴──────────────────────────────┴──────┴──────────────┴─────────────────┴────────┤
│             │ ████████████████████████▒▒▓▓▓░                                                         │
│             │ ■ 58.3 GB stays  ■ 4.8 GB will be added  ▨ 0.4 GB will be removed  ■ 1.2 GB not from   │
│             │ crate                                   After the next sync: 84.9 GB free of 148 GB    │
└─────────────┴────────────────────────────────────────────────────────────────────────────────────────┘
```

Columns:

| Column | Content |
|---|---|
| Change | "+" or "−" in the accent colour when the next sync will add or remove this row; empty otherwise. 20 pt wide, no header. VoiceOver reads "will be added" |
| Tick | `Toggle(sources:isOn:)` with `.toggleStyle(.checkbox)`. An artist's tick is mixed when some of its albums are off |
| Name | Artist bold. Album with year. Edition note in secondary colour on a second line |
| Tracks | Count |
| In the library | "FLAC, 16 bit", "FLAC, 24 bit", "MP3", "Opus", "AAC", "Apple Lossless". Blank for artists |
| On the iPod as | See the conversion table. "stays home" when unticked |
| Size | Size on the iPod after conversion, right-aligned, monospaced digits. 0 MB when unticked |

Conversion wording:

| At home | On the iPod as |
|---|---|
| FLAC, 16 bit, 44.1 or 48 kHz | "Apple Lossless" (same audio, bit for bit) |
| FLAC above 16 bit or 48 kHz | "Apple Lossless, 16 bit" and the rate, with a help tag: "The iPod classic can't play 24-bit files, so crate makes a 16-bit copy. The original isn't touched." |
| Opus | "AAC, 256 kbit/s" |
| MP3, AAC, Apple Lossless | "MP3, as it is" and so on |

Editions. When a ticked edition contains every recording of another, the smaller one starts unticked and says why: "all 12 tracks are on the Japan edition". Ticking it anyway is allowed; the note then reads "also on the Japan edition, takes 398 MB more". Editions that share only some tracks are ordinary albums and start ticked.

The inspector (trailing, 260 pt) shows the selected album: cover, artist, album, year, a track list with per-track format and size, where it lives at home (path, with "Show in Finder"), and its state on the iPod ("On the iPod since 12 March", "Will be added", "Stays home").

"Show Only Ticked" in the View menu hides unticked rows. Search filters artists and albums as you type.

### The capacity bar

A `safeAreaBar(edge: .bottom)` holding a 16 pt bar with a continuous-corner clip, and one caption line. Not glass.

| Segment | Fill | Legend |
|---|---|---|
| Stays | Primary label colour | "58.3 GB stays" |
| Will be removed | Primary colour, hatched | "0.4 GB will be removed" |
| Will be added | Accent | "4.8 GB will be added" |
| Not from crate | Tertiary label colour | "1.2 GB not from crate" |
| Free | Quaternary fill | trailing: "After the next sync: 84.9 GB free of 148 GB" |
| Over | Red, hatched, past the end | trailing, red: "9.0 GB too much. Untick something to sync." |

Segments animate to their new widths in 250 ms when a tick changes (no animation with Reduce Motion). Hovering a segment shows a popover-style help tag: "Will be added: 148 tracks in 9 albums, 4.8 GB". Clicking the "added" or "removed" segment opens Changes.

When nothing is pending the caption reads "63.0 GB from crate" and "85.0 GB free of 148 GB". With no iPod the bar is at half opacity and the caption starts "As of the last sync, 3 days ago".

### Changes, before a sync

A `List` with three sections. Rows are albums; opening one shows its tracks.

```text
│ Changes                                                 [⏏ Eject] [Sync 14 changes] │
│ Marlow's iPod, connected. 14 changes waiting.                                       │
├─────────────────────────────────────────────────────────────────────────────────────┤
│ Add 9 albums   148 tracks, 4.8 GB                                                   │
│  + The Paper Meridians, Low Sun Motel                                       312 MB  │
│      Better copy in the library: MP3 became FLAC. 11 tracks become Apple Lossless.  │
│  + Odile Marrow, Glasshouse Weather                                         498 MB  │
│      New in the library. 14 tracks become Apple Lossless, 16 bit.                   │
│  + Harbour Static, Night Ferry Timetable                                     98 MB  │
│      You ticked it. 12 MP3s copied as they are.                                     │
│ Remove 1 album   12 tracks, 0.4 GB                                                  │
│  − Vesper Lanes, Salt Year (2009)                                           398 MB  │
│      Smaller edition. Everything on it is on the Japan edition, which stays.        │
│ Update 4 albums   tags and covers only, no audio is copied                          │
│  ~ Tolliver Finch, Signal Fires                                                     │
│      2 titles corrected in the library.                                             │
```

Reasons, complete list: "You ticked it." "You unticked it." "New in the library." "Better copy in the library: MP3 became FLAC." "Smaller edition. Everything on it is on …, which stays." "No longer in the library." "Tags changed in the library." "Cover changed in the library." "Left over from a sync that was cut off."

A row has a context menu: "Leave This Out of the Sync" (unticks it, or for a removal, ticks it back), "Show in Selection", "Show in Finder".

Nothing to do: `ContentUnavailableView("The iPod is up to date", systemImage: "checkmark.circle", description: "It matches your selection. Last synced today at 21:19.")`.

### Changes, during a sync

The same list. Finished rows get a green `checkmark`, the current row is bold with "6 of 14" and names the track, waiting rows say "waiting". The list scrolls to keep the current row in view unless you've scrolled yourself.

```text
│ Changes                                           [⏏ Eject (off)] [Stop after this track] │
│ Syncing since 21:04. Don't unplug yet.                                                    │
├───────────────────────────────────────────────────────────────────────────────────────────┤
│ Add 9 albums   148 tracks, 4.8 GB                                                         │
│  ✓ The Paper Meridians, Low Sun Motel                                               done  │
│  + Odile Marrow, Glasshouse Weather                                              6 of 14  │
│      New in the library. Converting track 6 of 14, Tidewrack.                             │
│  + Harbour Static, Night Ferry Timetable                                         waiting  │
├───────────────────────────────────────────────────────────────────────────────────────────┤
│ ━━━━━━━━━━━━━━━──────────────────────────────────────────                                 │
│ 43 of 160 tracks. About 11 minutes left.     Stopping is safe: finished tracks stay,      │
│                                              and the next sync carries on from here.      │
└───────────────────────────────────────────────────────────────────────────────────────────┘
```

While syncing, the bottom bar swaps the capacity bar for a `ProgressView(value:total:)` and the two sentences above. The Dock icon shows the same progress. The Mac stays awake; closing the window keeps the sync running, and quitting asks once (see alerts). Ticks are locked during a sync, with the help tag "You can change the selection when the sync is done."

Order of work: removals first (to make room), then tag and cover updates, then additions, smallest albums first so that an early stop leaves the most albums complete.

### Stopped or cut off

"Stop after this track" finishes the current track, writes the iPod's database and returns to the before-sync view with the remaining changes still listed. A note sits above the list:

> **Stopped at 43 of 160 tracks.** The iPod is fine and plays everything that made it. The other 117 are still listed below.

If the cable was pulled or the Mac lost power, the next connection shows:

> **The last sync was cut off.** 43 of 160 tracks made it and they play. One half-copied file was cleaned up. The rest are listed below. [Sync 117 changes]

### After a sync

```text
│ Changes                                                              [⏏ Eject] │
│ Synced today at 21:19, in 15 minutes.                                          │
├────────────────────────────────────────────────────────────────────────────────┤
│ ⚠ 1 track didn't make it. Slipway.mp3 couldn't be read from the library.       │
│   Everything else is on the iPod.                                     [ Show ] │
│                                                                                │
│ 160 tracks = 147 added + 12 removed + 1 failed                                 │
│  ✓ Added 9 albums                                                      4.7 GB  │
│      113 converted to Apple Lossless, 34 copied as they are                    │
│  ✓ Removed Salt Year (2009)                                            0.4 GB  │
│  ✓ Updated tags and covers on 4 albums                                         │
├────────────────────────────────────────────────────────────────────────────────┤
│ ███████████████████████████░                                                   │
│ ■ 63.0 GB from crate  ■ 1.2 GB not from crate        85.0 GB free of 148 GB    │
└────────────────────────────────────────────────────────────────────────────────┘
```

Eject becomes the prominent button, because it's the next thing to do. A failed track stays in Changes as a pending addition with its reason, so the next sync retries it.

The system notification, if the app isn't frontmost: "Marlow's iPod is synced. 147 tracks added, 12 removed, 1 failed."

### Past syncs

A `Table`: Date, Duration, Added, Removed, Updated, Failed. Selecting a row shows that sync's list in the detail area, exactly as it looked when it finished. Empty: "No syncs yet. The first one will be listed here."

### iPod not connected

The Selection table stays usable. Before any iPod has been seen, the table is replaced by:

```text
│                           ┌──┐                                │
│                           │▭ │                                │
│                           │◯ │                                │
│                           └──┘                                │
│                     No iPod connected                         │
│     Plug it in to sync. You can still choose what goes on,    │
│     and crate will show the changes when the iPod is back.    │
```

Once an iPod is known, its absence only changes the subtitle ("Marlow's iPod, not connected. Last synced 3 days ago."), disables Sync and Eject and dims the bar. Changes then reads "These will happen at the next sync."

If the iPod is connected but disk use is off: "**This iPod is connected but crate can't see its disk.** Open the iPod in Finder and tick 'Enable disk use', then plug it in again." with "Open the iPod in Finder".

### An iPod crate hasn't seen before

An alert on connection. The safe choice is the default.

> **This iPod has music crate didn't put there**
> Ines's iPod holds 1,204 songs from another library. crate can add your selection next to them, or leave the iPod alone.
> [Keep its music and add mine] (default) [Don't touch this iPod] [Erase it and start fresh…]

"Erase it and start fresh…" opens the second alert:

> **Erase all 1,204 songs on Ines's iPod?**
> They'll be gone from the iPod for good. crate doesn't keep a copy.
> [Cancel] [Erase iPod] (destructive style, not default)

An empty new iPod gets no alert, only a note in Changes: "First sync to this iPod: 2,443 tracks, 62.6 GB. About 2 hours."

If the iPod was synced by crate from a different library folder: "**This iPod was filled from another library folder** (/Volumes/Old/Music). Syncing will replace those 2,100 tracks with your current selection." [Review the changes] [Don't touch this iPod]. "Review the changes" opens Changes; nothing happens until Sync.

### Eject

Eject unmounts and then confirms in the subtitle, with no alert: "Marlow's iPod is safe to unplug." The sidebar section title greys. If macOS refuses: "**The iPod is still in use by another app.** Quit Finder windows or apps that show the iPod and try again." with "Try again".

Unplugging without ejecting while idle shows a note at the next connection only if the database needed repair: "The iPod was unplugged without ejecting. crate checked it and everything is in order."

### Errors

Errors sit as a note above the list in the view they concern, with a yellow `exclamationmark.triangle`. They aren't alerts unless work can't continue.

| When | Text | Buttons |
|---|---|---|
| Library folder missing | "**crate can't reach your library** at /Volumes/Media/Music. The NAS may not be mounted. The iPod isn't affected." | "Try again", "Choose library folder…" |
| A track can't be read | "**1 track didn't make it.** Slipway.mp3 couldn't be read from the library. Everything else is on the iPod." | "Show" |
| A track can't be converted | "**1 track couldn't be converted.** Tidewrack.flac has a fault at 2:14. crate skipped it; the rest of the album is on the iPod." | "Show in Finder" |
| iPod full mid-sync | "**The iPod filled up sooner than expected.** 131 of 160 tracks are on it and play. Untick about 0.6 GB and sync again." | "Go to Selection" |
| iPod write error | "**The iPod stopped accepting files at track 44.** Nothing already on it was harmed. Old iPod disks do this when they're failing; try once more, and if it happens again, check the disk in Disk Utility." | "Try again" |
| iPod database unreadable | Alert: "**crate can't read this iPod's music database.** It may be damaged. crate won't write to the iPod in this state." | "Don't touch this iPod" (default), "Show iPod in Finder" |
| Library changed during a sync | "**The library changed while syncing.** crate finished with what it had. 3 more changes are now waiting." | "Sync 3 changes" |

### Alerts, the full list

1. An iPod crate hasn't seen before (above).
2. Erase iPod (above).
3. Quit during a sync: "**A sync is running.** crate will finish the current track, then quit. The rest waits for next time." [Finish track and quit] (default) [Keep syncing].

Forget This iPod… uses the same pattern as 2 with "Forget" as the action: "crate forgets what it put on Marlow's iPod. The music on the iPod stays."

### Settings

A `Settings` scene with one `Form`, `.formStyle(.grouped)`.

| Group | Control | Text |
|---|---|---|
| Library | Path with "Choose…" | "crate reads this folder and never changes it." |
| | Toggle | "Rescan when the app opens" (on) |
| Conversion | Picker | "Opus becomes: AAC 256 kbit/s / AAC 192 kbit/s" |
| | Text | "FLAC becomes Apple Lossless with the same audio. MP3 and AAC are copied as they are." |
| Editions | Toggle | "Leave smaller editions at home when a fuller one is ticked" (on) |
| After a sync | Toggle | "Eject the iPod when a sync finishes" (off) |
| | Toggle | "Show a notification" (on) |
| Destination | Picker | "Write to: the iPod / a folder for Finder to sync" |

## Fallback: a folder for Finder

If writing the iPod's database turns out not to be possible, crate fills a folder with converted files and the Music app or Finder does the last step. The window stays the same; five things change.

| Thing | Direct mode | Folder mode |
|---|---|---|
| Sidebar section title | iPod's name | "Folder for the iPod" |
| Subtitle | "Marlow's iPod, connected." | "Folder: ~/Music/crate" |
| Primary button | "Sync 14 changes" | "Fill folder with 14 changes" |
| Capacity | Read from the iPod | Set once in Settings: "iPod size: 160 GB (148 GB usable)". Caption: "Fits an iPod with 148 GB" |
| After a sync | Eject | A note: "**The folder is ready.** Now sync the iPod in Finder; crate can't do that part." with "Open the iPod in Finder" |

Not available in folder mode, and removed from the interface: Eject, the unknown-iPod alert, "not from crate", cut-off recovery. Stopping is still safe: files are written under a temporary name and renamed when complete.

First run adds one step after the scan: "**Tell the Music app about the folder, once.** In Music, choose File, Add to Library and pick ~/Music/crate. Then in Finder, select the iPod and sync music." with a "Show me" link to a short help page. This is the weak point of the fallback: the app can't see whether the iPod actually got the files, so it must never say "synced", only "the folder is ready".

## Accessibility

- Every control is a system control, so VoiceOver, Full Keyboard Access and Dynamic Type sizes in macOS come for free. Custom pieces: the capacity bar (one accessibility element whose value reads the legend as a sentence) and the change column (label "will be added" or "will be removed").
- Orange never stands alone: plus and minus signs, words in the legend, hatching for removal.
- Respects Reduce Motion (no bar animation), Increase Contrast (segments get a 1 pt separator in the label colour) and Reduce Transparency (system handles the glass).
- All sync results are also posted as accessibility announcements: "Sync finished. 147 added, 12 removed, 1 failed."

## Visual notes

- Type: system (SF Pro), standard text styles. Numbers in tables use `.monospacedDigit()`. No custom font; the kinship with sleeve is in the words, the orange and the count, not the typeface.
- Colour: system label and fill colours throughout. The accent is the one custom colour. Checked against the window background: `#D94F00` on white is 4.1 to 1 (used for symbols and the button fill, with white-on-accent avoided: the prominent button's label is the system's choice), `#FF8A47` on `#1E2023` is 7.0 to 1.
- Covers: 20 pt in table rows only at the album level, 160 pt in the inspector. No cover grid.
- App icon: a milk crate seen from the front with a few spines in it, one of them orange.

## Questions for the product

1. **How much can the iPod classic really play?** Apple's page lists formats but not the limit for Apple Lossless. The archive's own validation says "16 bit and 48 kHz at most". The conversion table assumes that; confirm on the device.
2. **Formatted capacity.** Read it from the volume. The "148 GB" in mocks comes from user reports.
3. **What exactly is a "smaller edition"?** This design says: every recording on it is also on a ticked edition. A remaster with the same titles but different audio is then a different album and stays ticked. That may put two near-identical albums on the iPod.
4. **Music crate didn't add.** "Keep its music and add mine" requires merging into an existing iPod database without disturbing it. If the writer can't do that safely, the alert loses its first button and that should be decided early.
5. **Play counts and ratings** made on the iPod are ignored. Say so in the README; some people expect them back.
6. **The library lives on a NAS.** A first sync reads 65 GB over the network. Time estimates need the real throughput, and the "library folder missing" state will be common on a laptop.
7. **The name** clashes with an existing iPhone app called Crates. Decide before anything is published.
