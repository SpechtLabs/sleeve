import { expect, test, vi } from "vitest";
import { errorSentence, request, withParams } from "@/lib/client";
import { clock, dayName, duration, quality, size } from "@/lib/format";
import { atticReason, byDay, meta, sharingLine, splitTitle, undoEffect } from "@/lib/history";
import type { Change, Track } from "@/lib/types";

test("lengths, sizes and formats read the way the page says them", () => {
  expect(clock(238)).toBe("3:58");
  expect(clock(3727)).toBe("1:02:07");
  expect(size(312_000_000)).toBe("312 MB");
  expect(size(2_940_000_000)).toBe("2.9 GB");
  expect(size(4_100)).toBe("4 kB");
  expect(quality({ codec: "flac", bits: 16, rate: 44100 })).toBe("FLAC, 16 bit, 44.1 kHz");
  expect(quality({ codec: "mp3", bitrate: 320 })).toBe("MP3, 320 kbit/s");
  expect(duration(40)).toBe("40 seconds");
  expect(duration(360)).toBe("6 minutes");
});

test("days are named from today backwards", () => {
  const now = new Date("2026-03-14T12:00:00").getTime();
  const at = (text: string) => new Date(text).getTime() / 1000;
  expect(dayName(at("2026-03-14T08:00:00"), now)).toBe("Today");
  expect(dayName(at("2026-03-13T23:00:00"), now)).toBe("Yesterday");
  expect(dayName(at("2026-03-09T10:00:00"), now)).toBe("9 March");
  expect(dayName(at("2025-12-24T10:00:00"), now)).toBe("24 December 2025");
});

test("an error is the server's sentence, or names the status", async () => {
  expect(errorSentence(409, '{"error":"That was taken back already."}')).toBe("That was taken back already.");
  expect(errorSentence(502, "<html>")).toContain("502");
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => new Response('{"error":"No."}', { status: 409 })),
  );
  await expect(request("/x")).rejects.toMatchObject({ status: 409, message: "No." });
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => new Response(null, { status: 204 })),
  );
  await expect(request("/x")).resolves.toBeUndefined();
  expect(withParams("/api/history", { q: "", before: 12 })).toBe("/api/history?before=12");
});

const track = (codec: string): Track => ({
  path: "a",
  dir: "A/B",
  album: true,
  tags: { title: "t", artist: "A", albumartist: "A", album: "B" },
  file: { codec, rate: 44100, bitrate: 900, duration: 200, size: 1000 },
});
const change = (over: Partial<Change>): Change => ({
  id: 1,
  kind: "added",
  title: "A - B",
  dir: "A/B",
  drop: 1,
  created: 0,
  undone: 0,
  ...over,
});

test("history says what undo will do before it does it", () => {
  expect(undoEffect(change({ added: [track("flac"), track("flac")], removed: [track("mp3"), track("mp3")] }))).toBe(
    "Moves these 2 files to the attic and puts back the 2 tracks it replaced.",
  );
  expect(undoEffect(change({ added: [track("flac")] }))).toBe("Moves this file to the attic.");
  expect(
    undoEffect(
      change({ kind: "aside", attic: [{ path: "p", was: "", why: "", title: "", drop: 1, size: 5, created: 0 }] }),
    ),
  ).toBe("Brings 1 file back from the attic to the inbox.");
  expect(meta(change({ added: [track("flac"), track("mp3")] }))).toBe("2 tracks, FLAC and MP3");
  expect(splitTitle("Kiln & Tide - Understudy")).toEqual({ who: "Kiln & Tide", what: "Understudy" });
  expect(splitTitle("f_00231")).toEqual({ who: "", what: "f_00231" });
  expect(atticReason("not-music")).toBe("Not music. It came along in a drop and wasn't opened.");
  expect(atticReason("something new")).toBe("something new");
});

test("history says what AcoustID hears, and until when that can be stopped", () => {
  const now = 1_800_000_000_000;
  const waiting = change({ added: [track("flac")], shared: { waiting: 1, sent: 0, due: now / 1000 + 5 * 3600 } });
  expect(sharingLine(waiting, now)?.text).toBe(
    "Your match is new there. sleeve sends it in 5 hours, unless you undo this.",
  );
  expect(undoEffect(waiting)).toBe("Moves this file to the attic. Nothing goes to AcoustID then.");
  const sent = change({ added: [track("flac")], shared: { waiting: 0, sent: 3, sentAt: now / 1000 } });
  expect(sharingLine(sent, now)?.title).toBe("Shared with AcoustID.");
  expect(sharingLine(sent, now)?.text).toContain("what 3 of these songs are");
  expect(undoEffect(sent)).toBe("Moves this file to the attic. AcoustID keeps what sleeve already told it.");
  expect(sharingLine(change({}), now)).toBeUndefined();
});

test("history groups by day and then by drop, newest first", () => {
  const now = new Date("2026-03-14T12:00:00").getTime();
  const at = (text: string) => new Date(text).getTime() / 1000;
  const days = byDay(
    [
      change({ id: 4, drop: 2, created: at("2026-03-14T11:00:00") }),
      change({ id: 3, drop: 1, created: at("2026-03-14T10:00:00") }),
      change({ id: 2, drop: 2, created: at("2026-03-14T09:00:00") }),
      change({ id: 1, drop: 1, created: at("2026-03-13T09:00:00") }),
    ],
    now,
  );
  expect(days.map((day) => day.name)).toEqual(["Today", "Yesterday"]);
  expect(days[0].drops.map((group) => [group.drop, group.changes.map((item) => item.id)])).toEqual([
    [2, [4, 2]],
    [1, [3]],
  ]);
});

test("a change in the library says what undo writes back", () => {
  const change = {
    id: 1,
    kind: "edited",
    title: "13 songs",
    dir: "",
    edited: 13,
    drop: 0,
    created: 0,
    undone: 0,
  } as Change;
  expect(meta(change)).toBe("13 songs");
  expect(undoEffect(change)).toBe("Writes the old tags back to these 13 songs and gives every file its old name.");
  expect(undoEffect({ ...change, edited: 1 })).toContain("this song");
  expect(atticReason("cover")).toContain("History");
});

test("an audiobook says what undoing it does", () => {
  const book = { ...change({ kind: "book" }), books: 12 };
  expect(meta(book)).toBe("12 files");
  expect(undoEffect(book)).toBe("Brings these 12 files back to the inbox, where you say what it is.");
});
