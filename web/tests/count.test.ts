import { expect, test } from "vitest";
import { countOf, countSentence, isPaused, othersSentence } from "@/lib/count";
import type { Drop } from "@/lib/types";

const drop = (over: Partial<Drop>): Drop => ({
  id: 1,
  name: "Pile",
  origin: "browser",
  state: "working",
  bytes: 0,
  others: null,
  created: 0,
  finished: 0,
  count: null,
  files: 0,
  ...over,
});

test("the terms always add up to the total", () => {
  const count = countOf(drop({ files: 214, count: { shelved: 121, asked: 15, attic: 29, known: 17, new: 32 } }));
  expect(count.total).toBe(214);
  expect(count.terms.reduce((sum, term) => sum + term.count, 0)).toBe(count.total);
  expect(countSentence(count)).toBe(
    "214 files = 121 shelved + 15 waiting for you + 17 already on your shelf + 29 in the attic + 32 still working",
  );
});

test("a term that is zero doesn't appear, and the order is fixed", () => {
  const count = countOf(drop({ state: "done", files: 12, count: { attic: 1, shelved: 11, asked: 0 } }));
  expect(count.terms.map((term) => term.key)).toEqual(["shelved", "attic"]);
});

test("files of a failed drop are stopped, not still working", () => {
  const count = countOf(drop({ state: "failed", files: 14, count: { new: 14 } }));
  expect(count.terms).toMatchObject([{ key: "stopped", count: 14, label: "stopped, safe in incoming" }]);
});

test("while receiving, the page's own number stands in", () => {
  expect(countOf(drop({ state: "receiving" }), 12)).toMatchObject({
    total: 12,
    terms: [{ key: "working", count: 12 }],
  });
  expect(countOf(drop({ state: "receiving" })).total).toBe(0);
});

test("a drop that waits with a reason is paused, not working", () => {
  const paused = countOf(
    drop({ state: "waiting", message: "MusicBrainz can't be reached.", files: 9, count: { shelved: 4, new: 5 } }),
  );
  expect(countSentence(paused)).toBe("9 files = 4 shelved + 5 paused");
  expect(isPaused(drop({ state: "waiting" }))).toBe(false);
  expect(countSentence(countOf(drop({ state: "waiting", files: 5, count: { new: 5 } })))).toBe(
    "5 files = 5 still working",
  );
});

test("taken back files are counted too", () => {
  expect(countSentence(countOf(drop({ state: "done", files: 3, count: { shelved: 2, undone: 1 } })))).toBe(
    "3 files = 2 shelved + 1 taken back",
  );
});

test("one file is singular", () => {
  expect(countSentence(countOf(drop({ state: "done", files: 1, count: { asked: 1 } })))).toBe(
    "1 file = 1 waiting for you",
  );
});

test("files that aren't audio stay out of the sum and get a sentence", () => {
  const count = countOf(drop({ files: 2, count: { shelved: 2 }, others: { ".jpg": 4, ".txt": 1, ".ini": 1 } }));
  expect(count.total).toBe(2);
  expect(count.others).toBe("6 other files (.jpg, .txt, .ini) weren't opened. They're in the attic.");
  expect(othersSentence({ ".cue": 1 })).toBe("1 other file (.cue) wasn't opened. It's in the attic.");
  expect(othersSentence(null)).toBe("");
});

test("audiobooks count on their own", () => {
  const count = countOf(drop({ state: "done", files: 14, count: { shelved: 2, book: 12 } }));
  expect(countSentence(count)).toBe("14 files = 2 shelved + 12 in your audiobooks");
});
