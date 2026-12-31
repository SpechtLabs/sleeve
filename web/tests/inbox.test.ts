import { expect, test } from "vitest";
import {
  byDrop,
  casesOf,
  findCase,
  fitSentence,
  foldSentence,
  hasSuggestion,
  kindOf,
  leftOut,
  matrix,
} from "@/lib/inbox";
import type { Candidate, CandidateRow, Question } from "@/lib/types";

function question(
  id: number,
  drop: number,
  why: Question["why"],
  files = 1,
  suggestion = { artist: "A", title: "T" },
): Question {
  return {
    id,
    drop,
    why,
    title: `q${id}`,
    state: "open",
    created: id,
    body: {
      files: Array.from({ length: files }, (_, index) => ({
        id: id * 100 + index,
        path: `f${index}.mp3`,
        codec: "mp3",
        tags: {},
        guess: suggestion,
        duration: 200,
        bitrate: 320,
        rate: 44100,
      })),
      candidates: [],
      suggestion,
    },
  };
}

test("why and the number of files decide the kind of case", () => {
  expect(kindOf(question(1, 1, "uncertain", 12))).toBe("edition");
  expect(kindOf(question(1, 1, "no-candidate", 6))).toBe("album");
  expect(kindOf(question(1, 1, "no-candidate", 1))).toBe("single");
  expect(kindOf(question(1, 1, "unknown"))).toBe("single");
  expect(kindOf(question(1, 1, "odd-track"))).toBe("belongs");
  expect(kindOf(question(1, 1, "replace", 10))).toBe("replace");
  expect(kindOf(question(1, 1, "restored"))).toBe("restored");
});

test("singles of one drop with a suggestion become one case", () => {
  const list = [
    question(1, 7, "uncertain", 12),
    question(2, 7, "unknown"),
    question(3, 7, "no-reliable"),
    question(4, 7, "unknown", 1, { artist: "", title: "" }),
    question(5, 8, "unknown"),
    question(6, 7, "unknown"),
  ];
  const cases = casesOf(list);
  expect(cases.map((item) => item.key)).toEqual(["1", "pile-7", "4", "5"]);
  expect(cases[1].questions.map((item) => item.id)).toEqual([2, 3, 6]);
  expect(cases[1].group).toBe(true);
  // One alone is no group.
  expect(cases[3].group).toBe(false);
});

test("a suggestion needs both an artist and a title", () => {
  expect(hasSuggestion(question(1, 1, "unknown", 1, { artist: "A", title: " " }))).toBe(false);
  expect(hasSuggestion(question(1, 1, "unknown"))).toBe(true);
  expect(hasSuggestion(question(1, 1, "damaged"))).toBe(false);
});

test("an address finds its case, and a grouped question opens alone", () => {
  const list = [
    question(2, 7, "unknown"),
    question(3, 7, "unknown"),
    question(4, 7, "unknown", 1, { artist: "", title: "" }),
  ];
  const cases = casesOf(list);
  expect(findCase(cases, list, null)?.key).toBe("pile-7");
  expect(findCase(cases, list, "pile-7")?.questions).toHaveLength(2);
  expect(findCase(cases, list, "3")).toMatchObject({ key: "3", group: false });
  expect(findCase(cases, list, "99")).toBeUndefined();
  expect(leftOut(cases[0], list).map((item) => item.id)).toEqual([4]);
});

const placed = (track: number, more: Partial<CandidateRow> = {}): CandidateRow => ({
  title: `Song ${track}`,
  file: `${track}.flac`,
  seconds: 200,
  off: 0,
  track,
  disc: 1,
  ok: true,
  acoustic: true,
  names: true,
  ...more,
});
const missing = (track: number): CandidateRow => ({
  title: `Song ${track}`,
  seconds: 240,
  off: 0,
  track,
  ok: false,
  acoustic: false,
  names: false,
});
const leftOver = (name: string): CandidateRow => ({
  file: name,
  seconds: 0,
  off: 0,
  ok: false,
  acoustic: false,
  names: false,
});
const candidate = (rows: CandidateRow[]): Candidate => ({
  release: String(rows.length),
  title: "Album",
  artist: "A",
  date: "2009",
  country: "",
  format: "CD",
  rows,
  ok: rows.filter((row) => row.ok).length,
  tracks: rows.filter((row) => row.track).length,
  layout: false,
});

test("fit sentences are built from counts", () => {
  const twelve = Array.from({ length: 12 }, (_, index) => placed(index + 1));
  expect(fitSentence(candidate([...twelve, leftOver("13.flac")]))).toBe(
    "12 of your 13 files fit. 1 file is left over.",
  );
  expect(fitSentence(candidate([...twelve, placed(13), missing(14)]))).toBe("All 13 files fit. Track 14 is missing.");
  expect(
    fitSentence(
      candidate([
        ...twelve.slice(0, 9),
        placed(10, { off: -6, ok: false }),
        placed(11, { off: 27 }),
        missing(12),
        missing(13),
      ]),
    ),
  ).toBe("All 11 files fit. 2 tracks are missing. 2 lengths differ.");
  expect(fitSentence(candidate([placed(1)]))).toBe("Your file fits.");
  expect(fitSentence(candidate([placed(1, { off: 3 })]))).toBe("Your file fits.");
});

test("rows that agree everywhere fold, and differences stay in view", () => {
  const files = Array.from({ length: 8 }, (_, index) => ({
    path: `${index + 1}.flac`,
    title: `Song ${index + 1}`,
    duration: 200,
  }));
  const a = candidate([...Array.from({ length: 7 }, (_, index) => placed(index + 1)), leftOver("8.flac")]);
  const b = candidate([
    ...Array.from({ length: 8 }, (_, index) =>
      placed(index + 1, index === 4 ? { off: -27, seconds: 227, ok: false } : {}),
    ),
    missing(9),
  ]);
  const lines = matrix(files, [a, b]);

  // 1 to 4 fold; 5 differs in b; 6 and 7 are too few to fold; 8 isn't on a; then the track nobody has.
  expect(lines.map((line) => ("fold" in line ? `fold:${line.fold.length}` : (line.row.file ?? "missing")))).toEqual([
    "fold:4",
    "5.flac",
    "6.flac",
    "7.flac",
    "8.flac",
    "missing",
  ]);
  expect("fold" in lines[0] && lines[0].sentence).toBe("Files 1 to 4 are the same in both.");
  expect("row" in lines[1] && lines[1].row.cells).toEqual([
    { same: true, text: "" },
    { same: false, text: "3:47, yours is 27 s shorter" },
  ]);
  expect("row" in lines[4] && lines[4].row.cells[0]).toEqual({ same: false, text: "not on this edition" });
  expect("row" in lines[5] && lines[5].row.cells).toEqual([
    { same: true, text: "" },
    { same: false, text: "9 Song 9, 4:00", note: "would be listed as a gap" },
  ]);
});

test("a different title is named, and many missing tracks are summed up", () => {
  const files = [{ path: "1.flac", title: "Intro", duration: 60 }];
  const lines = matrix(files, [
    candidate([placed(1, { names: false, title: "Prelude" }), missing(2), missing(3), missing(4)]),
  ]);
  expect("row" in lines[0] && lines[0].row.cells[0].text).toBe("called “Prelude”");
  expect("row" in lines[1] && lines[1].row.cells[0]).toEqual({
    same: false,
    text: "2 to 4, three tracks",
    note: "would be listed as gaps",
  });
});

test("the fold says how many candidates agree", () => {
  expect(foldSentence(2, 6, 3)).toBe("Files 2 to 7 are the same in all three.");
  expect(foldSentence(1, 3, 1)).toBe("Files 1 to 3 are the same.");
});

test("questions keep the order of their drops", () => {
  const list = [question(1, 7, "unknown"), question(2, 9, "unknown"), question(3, 7, "uncertain", 12)];
  expect(byDrop(list).map(([drop, own]) => [drop, own.map((item) => item.id)])).toEqual([
    [7, [1, 3]],
    [9, [2]],
  ]);
});
