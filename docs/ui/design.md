---
title: The web page
icon: mdi:palette
order: 6
createTime: 2026/12/28 22:28:44
permalink: /understanding/interface/
---

The design that the web page was built from, for people who work on it. The clickable prototype is `docs/ui/prototype/index.html` in the repository; it opens from the disk and uses invented artists and albums.

## The one idea: the count always adds up

Every drop gets one line of arithmetic, and it never lies:

```text
214 files = 121 shelved + 31 waiting for you + 29 in the attic + 1 damaged + 32 still working
```

A bar above it shows the same terms as segments. While sleeve works, the striped segment shrinks and the others grow, so the bar is the progress indicator. When the work ends, the same bar is the receipt in History. Each term is a link to the place where those files are.

The owner's question is "did it do the right thing with my music, and can I take it back?". A percentage can't answer that. A sum can: if 214 went in and the terms add up to 214, nothing fell on the floor. The manual archive run ended with exactly this sentence in its validation report (2,581 files = 2,418 + 132 + 31), and it was the line that made the result believable. sleeve prints it for every drop, live.

Rules that follow:

- The total is the number of audio files received. Files that aren't audio are counted in a sentence below ("6 other files were counted and not opened") and never enter the sum.
- A term appears only when it isn't zero. The order is fixed: shelved, waiting for you, in the attic, damaged, still working, stopped.
- The text is the legend. The bar is `aria-hidden`; nothing depends on colour alone.

## Principles that decide arguments

1. **Evidence before praise.** sleeve says what it compared and what agreed. It never says "success", "perfect match" or a similarity percentage. beets and wrtag both show a score ("Similarity: 94.4%", "NN.NN% match"); a score tells you how sure the program is, not why, so we show the reasons instead.
2. **Orange means "waiting for you", and nothing else.** Not links, not the logo, not buttons. If something is orange, a decision of yours is missing or a difference needs your eye. Settled things are ink.
3. **The heading is the question.** An inbox case is titled with what sleeve needs to know ("Which edition is this?"), not with the album name. The reason it's unsure is the next sentence.
4. **Show differences, fold agreement.** Rows that are the same in every candidate collapse into one line. beets does the same in its prompt: it prints only the tracks that change, as old to new.
5. **Undo, don't ask.** Anything that moves files can be taken back from History, so nothing reversible gets a confirmation. The one confirmation in the product guards the one irreversible act: deleting from the attic.
6. **Work continues without the page.** The page is a window onto the NAS. Every state must make sense if the tab was closed for an hour.
7. **Words from the record shelf, where they're plain.** Shelve, shelf, attic, gap, copy, edition. No "ingest", "job", "pipeline", "entity".

## Research that shaped decisions

Quotes were read through a fetch tool that summarises pages, so check the wording at the source before reusing a quote elsewhere. Picard, Adobe and Discogs pages that could not be fetched are marked.

| Source | What it says | What we did |
|---|---|---|
| Aza Raskin, [Never use a warning when you mean undo](https://alistapart.com/article/neveruseawarning/) | People click through warnings out of habit; an undo is safer than a question | No confirmation for filing, replacing, discarding or rules. Undo everywhere |
| NN/g, [Confirmation dialogs](https://www.nngroup.com/articles/confirmation-dialog/) | Confirm only actions with serious consequences; buttons should say what will happen, not Yes and No | One dialog, for "Delete all for good". Buttons: "Keep them" and "Delete 43 copies" |
| NN/g, [Progress indicators](https://www.nngroup.com/articles/progress-indicators/) and [Response time limits](https://www.nngroup.com/articles/response-times-3-important-limits/) | Over about 10 seconds, show how much is done, the steps and a rough time | Step line, the count, and "about 25 minutes left" per drop. A drop is acknowledged at once, before upload starts |
| WCAG 2.2, [2.5.7 Dragging movements](https://www.w3.org/WAI/WCAG22/Understanding/dragging-movements.html) | Anything done by dragging must also work with a single click | "Choose a folder" and "Choose files" are real buttons and come first in the tab order |
| MDN, [webkitdirectory](https://developer.mozilla.org/en-US/docs/Web/API/HTMLInputElement/webkitdirectory) and [webkitGetAsEntry](https://developer.mozilla.org/en-US/docs/Web/API/DataTransferItem/webkitGetAsEntry) | Folder picking reached phones only recently (iOS Safari 18.4, Chrome Android 132) | On phones "Choose files" is the main button; the folder button is hidden where unsupported |
| WCAG 2.2, [4.1.3 Status messages](https://www.w3.org/WAI/WCAG22/Understanding/status-messages.html) and [2.2.1 Timing adjustable](https://www.w3.org/WAI/WCAG22/Understanding/timing-adjustable.html) | Status must reach assistive tech without moving focus; a message that vanishes on a timer is a problem if it's the only route | No timed toast. "Last thing done" stays until the next action, with its Undo. History holds the same undo for good |
| Adrian Roselli, [Defining toast messages](https://adrianroselli.com/2020/01/defining-toast-messages.html) | Live regions don't suit interactive children | The Undo button is ordinary page content with a shortcut (`Z`), not inside an announcement |
| [beets autotagger guide](https://beets.readthedocs.io/en/stable/guides/tagger.html) | Strong matches apply without asking; the prompt offers apply, more candidates, skip, use as-is, enter search, enter ID. A separate prompt handles "already in the library" | Same escape hatches, as four named actions. Replacing a copy is its own kind of case with its own layout |
| [wrtag](https://github.com/sentriz/wrtag) README and web template | One candidate per job with a percentage, a before and after table, "use anyway", an MBID field | We keep the MBID field and the diff. We show up to three candidates side by side, because "which edition" is the commonest real question and one candidate can't answer it |
| MusicBrainz Picard docs, [matching](https://picard-docs.musicbrainz.org/en/v3.0/usage/match.html) | Files left, releases right; a missing track stays as a row with a different icon; match quality as green to red | Missing tracks stay as rows ("no file"). We dropped the colour scale: four colours for quality fail principle 2 |
| Panic, [Transmit synchronize](https://help.panic.com/transmit/transmit5/synchronize/) | "Simulate" lists what would be transferred or deleted before anything happens | The paste-a-link dialog compares first and files second. Rules show how many waiting files they'd let through before you save them |
| [MusicBrainz disc ID](https://musicbrainz.org/doc/Disc_ID) | One disc ID may link to several releases | The evidence line says "matches a MusicBrainz disc", and when several pressings share it: "filed as the earliest" |
| EAC logs, e.g. [this hydrogenaudio thread](https://hydrogenaudio.org/index.php/topic,87789.0.html) | "Accurately ripped (confidence 8)": a flat statement plus the basis for it | Evidence lines follow that shape: a bold claim, then what it rests on |
| Wikipedia, [Album cover](https://en.wikipedia.org/wiki/Album_cover) | The spine repeats artist and title so albums can be told apart when packed tight; inner sleeves have a round cut-out so the label can be read | List rows are spines: a colour edge, the artist in condensed bold, the title. The logo and the drop target are a sleeve with its centre hole |
| Lightroom import (Adobe pages returned 403; from search snippets only) | Suspected duplicates stay visible, greyed, with the reason | Second copies aren't hidden. They're a term in the count and rows in the attic, each with why |

## What we rejected

| Idea | Why not |
|---|---|
| A similarity percentage per candidate | False precision, and it hides the reason. "All 13 files fit. Track 14 is missing." is shorter and checkable |
| Green, yellow, red match colours (Picard) | Colour would then mean quality in one place and "needs you" in another |
| A toast with a timed Undo | Disappears while you're reading the next case. Fails 2.2.1 unless a permanent route exists, and then the toast adds nothing |
| A dashboard page with totals, charts and "library health" | Nobody asked how many FLACs there are. The drop page is the home page |
| Cards with rounded corners and shadows for jobs and cases | They make every item look equally important. Rows on a shelf, with rules between them, read faster |
| A dashed rounded drop rectangle with a cloud icon | Every uploader has it. The whole page takes the drop; the sleeve drawing only says so |
| Confirming every destructive-sounding action | See Raskin. The attic exists so that "discard" is safe |
| Icons in the navigation | Five words are clearer than five pictures, and "attic" has no honest icon |
| A separate "pile" wizard | A pile is a drop like any other. Its unsure files become one inbox case that can be accepted together |
| A purple or blue brand colour, a gradient, a hero image | No meaning to attach to them |
| A monospace face for paths and numbers | Tabular figures in the text face do the job without a second family |

## Information architecture

Six pages and one sub-page. The rail lists them in the order music travels.

| Page | Route | Rail shows | Answers |
|---|---|---|---|
| Drop | `/` | "2 running" or nothing | Where do I put music, and what's it doing now? |
| Inbox | `/inbox`, `/inbox/{case}` | Orange count of cases | What does sleeve need from me? |
| Rules | `/inbox/rules` | (linked from the inbox head) | What is answering on my behalf? |
| Library | `/library` | Number of songs | What do I have, and what about it is wrong? |
| Gaps | `/gaps` | Number of albums | Which albums are incomplete? |
| History | `/history`, `/history/{entry}` | | What did it do, why, and how do I take it back? |
| Attic | `/attic` | Size, "2.9 GB" | What left my library and can I get it back? |

Shell, desktop: a 216 px rail on the left with the wordmark, the six links, and at the foot "Last thing done" with Undo, the connection line, the theme switch and the keys link. Content sits in one column, at most 1,320 px wide; the library takes up to 1,680.

Shell, phone (under 860 px): the rail becomes a top bar with the wordmark and the connection line. The six links move to a bottom bar of text tabs, 52 px tall. After you act, a dark strip above the tabs says what was done, with Undo; it stays until the next action.

Dropping files works on every page. The page you're on gets an ink outline and the title "Let go to drop 14 files"; on release you land on Drop.

## Screens

### Drop

Purpose: take music in, show what's running, let you leave.

Layout: the sleeve drawing (200 px) left, heading, one sentence, two buttons. Then "Working now", one row per drop: name, when and how much, the step line, the count, one sentence of detail, then what the files turned out to be. Then "Finished today" with the same rows minus steps.

A drop's name is the folder's name, the file's name, or "Recovered pile" style wording when many loose files arrive ("Pile of 214 files" if nothing better is known).

Steps, in order, as the user sees them: Receive, Check, Identify, Tag, Verify, Shelve. ("Place" in the pipeline is "Shelve" in the interface.)

| State | What shows |
|---|---|
| Empty | Heading "Nothing running". "Drops show up here with a count of every file, so you can see where each one went." Then the watched-folder hint: "Rip software can also write into the watched folder /media/.sleeve/incoming. sleeve picks a folder up once it has been still for a minute." |
| Dragging over | Ink outline, the disc slides into the sleeve, title "Let go to drop 14 files" |
| Receiving | Step Receive is current. Detail: "Sent 7 of 12 files, 212 MB of 388 MB." Count shows all files as still working |
| Busy | As in the prototype. Detail names the album and track in hand: "Now verifying Night Ferry Timetable, track 5 of 12." |
| Unsure | The orange term appears: "13 waiting for you", linked to the inbox case |
| Failed step | Red note inside the row, see errors. The affected files are "stopped, safe in incoming" in the count |
| Done | Row moves to "Finished today". Right under its name, before the count, stands what it turned out to be: cover, artist, title, and where it is ("Already on your shelf, on Low Sun Motel (2006)"). That holds for music you had already, too. A single song also shows the quality of your copy and a play button. At most 5 songs or albums, then "And 38 more" |
| Offline | Ink banner across the top, see errors. Rows stay, dimmed to 60%, with "as of 14:32" |

Copy:

- Heading: "Drop music here, then walk away"
- Body: "An album folder, a single file or a whole pile of them. sleeve works out which it is, and only asks when it isn't sure."
- Buttons: "Choose a folder", "Choose files"
- Hint: "You can drop anywhere on this page. Nothing reaches your library until it's checked twice."
- Section: "Working now", with "You can close this page. The work carries on."
- Section: "Finished today", link "All history"

### Inbox

Purpose: one decision per case, made with the differences in view.

Layout, desktop: a 290 px queue on the left, oldest first, each row a spine with the question in orange. The case fills the rest. With nothing selected the first case opens.

Every case has the same skeleton:

1. Cover, the question as the heading, one or two sentences saying why sleeve is unsure, then the facts (folder or file name, format, which drop).
2. The comparison.
3. The decision row: one primary button whose label says what will happen, then the other actions as text buttons.
4. One line of reassurance where it's true: "Whatever you choose can be undone from History."

After a decision the case leaves the queue and the next one opens. "Last thing done" updates.

"Select several" turns the queue into a list with checkboxes, grouped by drop. It has one action, "Move 12 files to the attic", because setting aside is the only answer that fits different questions. The case beside it stays open, so you can listen before you tick.

There are four kinds of case. Each has its own comparison.

**Which edition is this?** (several releases fit)

A table. Column one is your files in order: number, title, length. Then one column per candidate, at most three. Each candidate's header is a radio button with the name, "2009, CD, 12 tracks", and a fit sentence. Cells say "same" in grey when title and length agree, and otherwise state the difference on an orange-washed cell: "6:48, yours is 27 s shorter", "not on this edition". Tracks a candidate has and you don't are rows with "no file" on the left. Runs of rows that are the same in every candidate fold into "Tracks 2 to 7 are the same in all three. Show them".

Fit sentences are built from counts, in this order: "All 13 files fit." or "12 of your 13 files fit. 1 file is left over." Then "Track 14 is missing." or "5 tracks are missing". Then "3 lengths differ." A length differs when it's more than 3 seconds off.

sleeve may mark one candidate "Suggested: it explains every file." and preselect it. It still doesn't file it without you (D5).

Primary: "File as Salt Year (Japan edition)". Others: "Paste a MusicBrainz link", "Keep my tags", "Move to the attic".

**Who made this recording?** (a single MusicBrainz doesn't know)

Two columns. Left, "Your file": a play button and the tags as they are. Right, "sleeve's suggestion": Artist and Title as editable fields, "Goes to" as a path, and one sentence of reasoning. Below, the rule offer in a grey box with a checkbox: "Do this for every file like it." followed by the rule in words and "3 more files waiting in the recovered pile match this rule and would go through now."

Primary: "File as a single" or, with the box ticked, "File as a single and save the rule".

**Accept these 28 together?** (a pile's leftovers)

A table with a checkbox per row, all ticked: File (play button, artist, file name), Suggestion, Why sleeve thinks so. Rows without a suggestion have no checkbox, say "Needs you" in orange and link to their own case. Untick a row to pull it out of the batch; it becomes its own case.

Primary: "Accept 28 suggestions" (the number follows the ticks). Others: "Move all 31 to the attic". Note: "The 3 without a suggestion stay in the inbox."

**Replace your MP3 with this FLAC?** (quality rules 4 and 5 can't decide)

Two columns, "On your shelf" and "New copy", each with a play button, Format, Size, Tracks, date, and a small spectrum sketch with an orange line where the treble stops. Values that differ are washed orange on the new copy's side. One sentence explains what the picture means.

Primary is the safe choice: "Keep my MP3, new copy to the attic". Others: "Replace with the FLAC", "Keep both as separate editions".

The same layout serves "different codecs, which is better?" and "the new copy lacks a track the old one has".

States:

| State | What shows |
|---|---|
| Empty | "Nothing is waiting for you". "sleeve only asks when the evidence disagrees. Everything dropped so far went through on its own or has been decided." Button "See what it did" |
| Loading a case | The skeleton with grey bars after 250 ms, never a spinner |
| Case changed under you | (a rule or a later drop settled it) "This one no longer needs you. A rule filed it a moment ago." with "Next case" |
| Link dialog | Title "Paste a MusicBrainz link". "A link to the release, or to the recording for a single. sleeve then shows how your files fit it before anything is filed." Buttons "Cancel", "Compare with my files". The result is an edition table with one candidate |
| Bad link | Under the field: "That isn't a MusicBrainz release or recording link." or "MusicBrainz doesn't answer right now. Your files stay in the inbox; try again in a minute." |

### Rules

A table: On (checkbox), "When a file name", "sleeve files it as", Used, Delete. Heading "Rules that answer for you". Body: "Each rule began as a decision you made in the inbox. A rule steps aside when a fingerprint contradicts it, and the file comes to you instead." Empty: "No rules yet. When you decide a single in the inbox, you can tick 'Do this for every file like it'."

Deleting a rule is undoable and doesn't move files the rule already filed.

### History

Purpose: evidence and undo.

Layout: grouped by day. Within a day, each drop appears as its count, followed by the albums and singles it produced as spines with a one-line summary ("Disc layout matched. Replaced an MP3 copy."). Your own acts (decisions, rules, undos, attic deletions) are entries too, with "You" as the artist. A search field filters by artist or album.

Opening a spine unfolds the evidence beneath it: the cover at 160 px and a list of statements, each a bold claim and its basis, with a tick. Statements that changed something outside the album (replaced a copy, filled a gap) carry an orange ring instead of a tick, because they're what you'd want to undo.

Evidence lines, in pipeline order. Use only those that apply:

- "**Identified by disc layout.** The 11 track lengths match a MusicBrainz disc to the exact sector, and the titles agree."
- "**Identified by fingerprint.** Every track fits one release by fingerprint, length and title."
- "**You chose the edition.** Salt Year (Japan edition), on 12 March."
- "**A rule filed it.** Names ending in (Wren Okafor vocal cover)."
- "**Several pressings share this disc.** Filed as the earliest, since the audio is the same."
- "**Checked.** All 11 files decode without faults." or "2 files carry small decoder faults that were already in what you dropped."
- "**Fixed a wrong length header** on 3 files. The audio wasn't touched."
- "**Verified.** After tagging, the audio is identical to what you dropped, sample for sample."
- "**Shelved.** The Paper Meridians/Low Sun Motel (2006)/ 11 FLAC files, 312 MB, with cover."
- "**Replaced a worse copy.** Your MP3 version (192 kbit/s, 11 tracks) moved to the attic."
- "**Filled 4 gaps** in an album you had. 2 gaps left."
- "**Jellyfin has it.**" or "Jellyfin hasn't scanned yet."

Then the undo: button "Undo this import" with the consequence beside it, "Moves these 11 files to the attic and puts your MP3 copy back." After undo the spine is struck through and the note reads "Undone today at 15:02. The FLAC copy is in the attic and your MP3 copy is back on the shelf." with "Redo the import".

When undo isn't possible the button is replaced by the reason: "Can't be undone: the copy it replaced was deleted from the attic on 14 March."

Empty: "Nothing has happened yet". "Every import, decision and undo is listed here with the evidence behind it." Button "Drop some music".

### Attic

Purpose: show that nothing was lost, and let you delete on purpose.

Layout: heading "The attic", "43 copies that left your library, 2.9 GB. They stay here until you delete them." A table: Copy (cover, artist, what), "Why it's here", Size, and per row "Put back" and "Delete". Top right, in red outline: "Delete all for good…".

Reasons, word for word: "Replaced today by a FLAC rip of the same album." "Same audio as a file that was kept, such as Slipway (1).mp3 next to Slipway.mp3." "Damaged: the file has a 2 MB hole at 1:12." "You kept your MP3 instead, on 12 March." "You discarded it from the inbox on 9 March." "Import undone on 15 March."

"Put back" restores a copy to the shelf, or to the inbox if its place is taken, and says which.

The confirmation, the only one in the product:

> **Delete all 43 copies for good?**
> This frees 2.9 GB and it's the one thing sleeve can't undo. Your library isn't touched: every one of these has a better or equal copy on the shelf, except the 2 you discarded yourself.
> [Keep them] [Delete 43 copies]

"Keep them" has focus. Escape keeps them. If History entries would lose their undo, add: "7 imports in History can't be undone afterwards."

Empty: "The attic is empty". "Copies that sleeve replaces, second copies and anything you discard are kept here until you delete them. sleeve never deletes audio by itself."

### Gaps

Purpose: a shopping list, at a glance.

Layout: heading "Albums with gaps", "4 albums on your shelf are missing songs. Drop a missing track in any format and it fills the gap." Button "Copy as a shopping list" (plain text, one album per paragraph). Each album is a row: cover, artist, album, "2 of 12 missing", then a strip with one mark per track (filled when you have it, hollow when you don't) and the missing titles. "Hide this album" removes it from the list for good; hidden albums sit behind a link at the foot.

A second section, "Discs sleeve can't fill", lists DVD, Blu-ray and cassette discs of releases you have, one line each, with: "These releases include a DVD or cassette. No songs are missing from their audio CDs, so they're listed once and left alone."

If a file for a gap is waiting in the inbox, the row says so in orange with a link.

Empty: "No gaps". "Every album on your shelf has all its tracks."

### Library

Purpose: see everything, and correct it without leaving the page.

Layout: search and flaw filters on top. Below, three columns: artists (200 px), the shelf with albums that open in place, and the editor (340 px). Under 1,240 px the editor covers the lower part of the window once something is selected; on a phone the artists become a row to swipe.

Rules:

- **Only touched fields are written.** Mixed values read "13 different, kept", with the commonest ones to pick from.
- **The preview needs no dialog.** Old and new values stand above the button, and the button names the effect: "Change year on 13 songs".
- **Dragging is never the only way.** "Move to…" and "Pick up" do the same with clicks and keys. While dragging, a strip says what letting go does: "“Last Ferry” becomes track 4".
- **Nothing jumps.** After a change the selection follows the songs to their new names; the search, the filter and open albums stay. Escape gives back one thing at a time.
- **What happened stands where you look.** "Changed year on 13 songs. Undo" appears in the editor, so it never covers the list.
- **MusicBrainz is compared first.** Yours and theirs side by side, song by song, with the orange wash only on differences. Songs whose length doesn't fit start unticked.
- Selected rows are inverted. An album or song without a cover shows a dashed frame, here where covers are looked after, and no drawn one.

## Errors

An error says what happened, what is safe, and what to do. It sits where the problem is, never in a toast.

| When | Copy | Actions |
|---|---|---|
| Verify failed | "**The tagged copy didn't match the original, so sleeve stopped.** Your library is unchanged and your 14 files are safe in incoming. This usually means the disk hiccuped while writing." | "Try again from Tag", "Move the files to the attic" |
| Upload broke | "**The upload broke off when the connection dropped.** The 7 files that arrived are kept. Drop the same folder again and sleeve sends only the 5 that are missing." | none; a fresh drop resumes |
| Page offline | "**Lost the connection to sleeve.** The work carries on on the NAS; this page just can't see it. Uploads pause and pick up where they stopped. Trying again in 8 seconds." | "Try now" |
| Damaged file | "**1 file is damaged.** Borrowed Coat (acoustic).mp3 has a 2 MB hole at 1:12. It's in the attic and on your gaps list; the rest of the drop went through." | "Show it in the attic" |
| Nothing was audio | "**Nothing in that drop was audio.** sleeve counted 9 files (pictures, a PDF) and opened none of them. Nothing was kept." | none |
| Disk full | "**The NAS is out of space, so sleeve paused.** Nothing was lost; 3 drops are waiting. The attic holds 2.9 GB you could free." | "Open the attic" |
| MusicBrainz unreachable | "**MusicBrainz doesn't answer, so identifying is paused.** Checking carries on. sleeve tries again by itself, less often the longer it takes." | none |
| Not allowed | "**You're signed in as someone sleeve doesn't know.** Ask the owner to add your Tailscale name to the list of allowed users." | none |
| Session over | "**You're signed out.** The work carries on on the NAS. Sign in again to see it." | Sign in |
| Signed in, but not allowed | A page of its own: "**sleeve doesn't know you.** You're signed in as NAME. Ask the owner to let you in." | Try again |
| Shelf move failed midway | "**sleeve was interrupted while swapping two copies and has put things back.** The old copy is on the shelf, the new one is in incoming." | "Try again" |

## Keyboard

Shortcuts are single keys and are off while a text field has focus. `?` opens the list.

| Key | Does |
|---|---|
| `G` then `D`, `I`, `H`, `A`, `P` | Go to Drop, Inbox, History, Attic, Gaps |
| `J`, `K` | Next, previous item in the queue or list |
| `1`, `2`, `3` | Pick a candidate |
| `Enter` | The primary action of the case |
| `L` | Paste a MusicBrainz link |
| `T` | Keep my tags |
| `X` | Move to the attic |
| `Space` | Play or stop 20 seconds of the file in focus |
| `Z` | Undo the last thing done |
| `O` | Choose files to drop |
| `Esc` | Close a dialog, keeping things as they are |

Tab order follows reading order: rail, then content. Candidate radios are one tab stop with arrow keys between them. On a page change, focus moves to `main`.

## Phone

The phone is for checking and for easy decisions.

- Bottom tabs as text; the inbox count sits beside its word.
- Drop: the drawing shrinks to 112 px, buttons are 44 px tall, the count wraps under the bar.
- Inbox: the queue is its own screen. A case opens full width with "Back to the 4 waiting". Candidates become a list of radio rows with their fit sentences, and the table below shows your files against the chosen candidate only. The primary button is full width and sticks above the tabs.
- Tables in Attic and Rules keep their columns and scroll sideways inside their frame.
- Keyboard hints are hidden.

## Accessibility

- Contrast: all text meets 4.5 to 1, see the token table. The orange fill and the attic grey meet 3 to 1 against both backgrounds as graphics.
- Colour never works alone: differences carry words, the count carries labels, the current page is bold with an ink bar.
- One live region per page, present from load: the "Working now" list is `aria-live="polite"` and announces only when a drop changes step or finishes, never per file. Errors are `role="alert"`. "Last thing done" is a polite status.
- The confirmation is `role="alertdialog"`, traps focus, and returns it to the button that opened it.
- Targets are at least 24 by 24 px on desktop and 44 px tall on phones.
- Focus is a 3 px blue outline with 2 px offset, the only blue in the interface.
- The spectrum sketch has a text alternative: "Loudness by pitch. The treble stops sharply at 16 kHz."
- Covers are decorative and hidden from assistive tech; the artist and title are always in text beside them.

## Motion

Four things move, each for a reason.

| What | How | Reduced motion |
|---|---|---|
| The striped "still working" segment drifts | 1.2 s linear loop | Stripes stand still |
| The dot after the current step blinks | 1.4 s ease | Solid dot |
| The disc slides into the sleeve while you drag over the page | 240 ms, `cubic-bezier(0.2, 0.7, 0.2, 1)` | Jumps |
| A decided case leaves and the next arrives | 160 ms cross-fade, no slide | Instant |

Count segments change width with a 300 ms ease when numbers change. Nothing animates on page load, and nothing bounces.

## Tokens

### Colour

Ratios are WCAG contrast, computed from the hex values.

| Token | Light | Dark | Use | Contrast |
|---|---|---|---|---|
| `paper` | `#ffffff` | `#17191c` | Page | |
| `well` | `#f1f2ef` | `#212428` | Selected row, picked column, rule box | |
| `ink` | `#15181b` | `#f0f1ee` | Text, primary button, shelved segment | 17.8 on paper, 15.9 on well (dark 15.5, 13.7) |
| `ink-2` | `#555b61` | `#a6abaf` | Secondary text | 6.9 on paper, 6.1 on well (dark 7.6, 6.7) |
| `rule` | `#d8dbd6` | `#363a3f` | Hairlines between rows | decorative |
| `edge` | `#81878c` | `#7d8388` | Field borders, working stripes | 3.6 on paper (dark 4.6) |
| `sticker` | `#f05a00` | `#ff7a2e` | Waiting segment, inbox count, difference marker | 3.4 on paper, 3.0 on well (dark 6.8) |
| `on-sticker` | `#15181b` | `#15181b` | Text on sticker | 5.2 (dark 6.9) |
| `sticker-ink` | `#ad3d00` | `#ff9d66` | Orange text: the question in the queue | 6.1 on paper, 5.4 on well (dark 8.6, 7.6) |
| `sticker-wash` | `#fff0e4` | `#3a2618` | Cells that differ | ink on it 16.0 (dark 12.6) |
| `good` | `#0b6b3a` | `#63cf8f` | Evidence ticks, connected dot | 6.6 (dark 9.1) |
| `bad` | `#b3261e` | `#ff938b` | Errors, damaged segment, delete | 6.5 (dark 8.2) |
| `bad-wash` | `#fbe9e7` | `#3d2422` | Error note background | ink on it 15.2 (dark 12.6) |
| `attic` | `#868c91` | `#6f757a` | Attic segment | 3.4 on paper (dark 3.8) |
| `focus` | `#1746e0` | `#9db2ff` | Focus outline | 7.0 on paper (dark 8.6) |

Dark mode follows the system and can be switched in the rail; the choice is stored in `localStorage`.

### Type

One family: Archivo variable with its width axis (`@fontsource-variable/archivo/wdth.css`, OFL 1.1, weight 100 to 900, width 62 to 125). Width is the expressive axis: names on spines and headings are condensed and heavy, like the lettering on a jewel-case spine, and reading text is at normal width. Figures are tabular wherever numbers line up. There is no italic and no monospace.

It's a sibling to ai-gateway's Overpass (both are plain grotesques set in black on white with small radii) without being the same face, and the condensed cut gives sleeve its own voice.

| Role | Size / line | Weight | Width |
|---|---|---|---|
| Wordmark | 30 / 1 | 850 | 62 |
| Page heading, the question | 38 / 1.05 (30 on phones) | 750 | 72 |
| Section heading | 24 / 1.2 | 700 | 78 |
| Row heading, drop name | 18 / 1.35 | 600 | 88 |
| Spine artist | 16 / 1.2 | 750 | 75 |
| Lede | 18 / 1.45 (16 on phones) | 400 | 100 |
| Body, tables | 15 / 1.5 | 400, 650 for emphasis | 100 |
| Small | 13 / 1.45 | 400 | 100 |

Lines of prose stop at 62 to 70 characters.

### Space, radius, lines

- Spacing steps: 4, 8, 12, 16, 24, 32, 48, 72 px.
- Radius: 2 px on buttons, fields and dialogs. Covers, bars and table cells are square, because sleeves are. The inbox count and play buttons are round, like stickers.
- Lines: 1 px `rule` between rows; 2 px `ink` above a list or table to say "a shelf starts here"; 1.5 px `ink` around buttons.
- No shadows. The dialog sits on a 45% ink scrim with an ink border.
- The count bar is 14 px tall with 2 px gaps between segments.

### Covers in the prototype

The prototype draws abstract covers from the album name (five patterns, nine palettes). The product uses the real embedded cover and falls back to the same generated one, so an album without art still has a face and a spine colour. The spine's edge colour is the cover's dominant colour.

## Self-critique of the first version

What looked generic in the first pass, and what happened to it:

- The drop target sat in a grey rounded box with a headline, the classic hero card. The box is gone; the drawing and heading stand on the page and the whole window takes the drop.
- The disc's label was orange, purely as decoration. That broke principle 2, so it's grey.
- The inbox count was a pill floating over the tab label on phones. It now sits beside the word.
- The failed drop showed "14 still working" with moving stripes. It needed its own term: "stopped, safe in incoming", drawn as a still, red-outlined segment.
- Candidate headers said "sleeve's suggestion: it explains every file", which wrapped into four lines. Now "Suggested: it explains every file."
- The phone inbox squeezed a four-column table into 390 px. It now shows one candidate at a time, chosen from a list above.
- Undo lived only in the rail, which phones don't have. A strip above the tabs carries it there.

Still imperfect: the rail is a conventional rail, and the Attic and Rules tables are plain tables. Both are the right tool, so they stay plain.

## As built

The page in `web/` follows this document. Where it differs, [api.md](../reference/api.md) or the first run against a real sleeve decided:

| Design | As built | Why |
|---|---|---|
| Six steps | Four: Receive, Check, Identify, Shelve | Tagging and verifying happen inside Shelve, album by album |
| Terms: shelved, waiting, attic, damaged, working, stopped | shelved, waiting for you, already on your shelf, in the attic, taken back, still working, stopped | The API counts `known` and `undone` and has no `damaged` state: a damaged file becomes a question |
| "6 other files were counted and not opened" | "6 other files (.jpg, .txt) weren't opened. They're in the attic." | sleeve keeps them in the attic instead of dropping them |
| Four kinds of case | Eight headings, four layouts | See the table in api.md. Editions, albums without a release and damaged files share the track table; singles, odd tracks, failed and restored files share the two columns |
| A pile's leftovers are one case | The page groups one-file questions of the same drop that carry a suggestion, and sends one answer each | The API has no group |
| "Suggested: it explains every file" | The first candidate is preselected and makes no claim | The API doesn't rank candidates. "The disc layout matches exactly" appears when `layout` is true |
| A spectrum sketch in quality cases | A "Noticed" line: "treble cut off like an MP3" | A question carries the `lowpass` flag but not the cut-off frequency |
| Play buttons on both copies | Only on the new copy | `existing.tracks` has no paths to play |
| Rules have an on and off switch | Rules can only be deleted | The API has list, preview and delete |
| "Redo the import" after an undo | Not there | An undo can't be undone; drop the music again |
| Evidence lines written by the page | The server's sentences, plus "On the shelf" and "Took N tracks off the shelf" from the change itself | |
| The count segments cross-fade, a timed strip on phones | "What the page just did" is a strip with OK, and Undo when the last change can be taken back; it has no timer, on desktop too | One mechanism for both widths |
| Attic reasons as sentences from the server | The page turns the codes (`replaced`, `duplicate`, `worse`, `discarded`, `undone`, `not-music`) into sentences | An unknown code is shown as it is |
| Dark mode follows the system until changed | Same, with a Light or Dark link in the rail and top bar | |

## Questions this raises for the product design

1. **The inbox has four kinds of case, not one.** The first design described "up to three candidates next to your files", which fits editions only. Single identity, quality conflicts and pile leftovers need their own payloads from the API.
2. **Listening is evidence.** A 20-second play button settles "which recording is this?" faster than any table. It needs an endpoint that streams a file from incoming and from the attic with range requests. Not in the design yet.
3. **The count needs per-file outcomes.** The API must report, per drop, how many audio files are in each state, plus the number of non-audio files, and keep those numbers after the drop finishes.
4. **Undo needs rules for dependants.** What happens when you undo an import that a later drop filled gaps in, or one whose replaced copy was deleted from the attic? Proposal: undo names what else it takes along, and says plainly when it's no longer possible.
5. **Deleting from the attic breaks undos.** The dialog should say how many. An age filter ("older than 90 days") may be a better default than "all".
6. **Suggestions and D5.** Bulk accept only works if sleeve ranks candidates and shows its pick. That's a suggestion, not a guess, but D5 should say so.
7. **Gaps is missing from the page table**, and it needs two things the pipeline doesn't mention: discs that can never be filled by audio (DVD, cassette), and "hide this album".
8. **Rules need a home and a precedence.** Where they're listed, what happens when two match, and that deleting one doesn't move files.
9. **Folder upload from a phone** only works on recent browsers. Multi-file upload must be a first-class path, not a fallback.
10. **"Keep both as separate editions"** appears as a choice in quality cases. The layout section allows edition folders; the replace rules don't yet say the user can force one.
