import { baseName, clock, inWords, plural } from "./format";
import type { Candidate, CandidateRow, Question } from "./types";

export type Kind = "edition" | "album" | "single" | "belongs" | "damaged" | "replace" | "failed" | "restored";

const fileCount = (question: Question) => question.body.files?.length ?? 0;

/** Which layout a question gets. */
export function kindOf(question: Question): Kind {
  switch (question.why) {
    case "uncertain":
      return "edition";
    case "no-candidate":
      if (fileCount(question) <= 1) return "single";
      return question.body.candidates?.length ? "edition" : "album";
    case "unknown":
    case "no-reliable":
    case "clip":
      return "single";
    case "odd-track":
    case "second-file":
      return "belongs";
    case "damaged":
    case "replace":
    case "failed":
    case "restored":
      return question.why;
    default:
      return fileCount(question) > 1 ? "album" : "single";
  }
}

export const headings: Record<Kind, string> = {
  edition: "Which edition is this?",
  album: "What is this album?",
  single: "Who made this recording?",
  belongs: "Does this song belong to the album?",
  damaged: "This file is damaged. Keep it anyway?",
  replace: "Replace your copy with this one?",
  failed: "sleeve couldn't tag this file",
  restored: "Back from the attic. Where does it go?",
};

/** What the page asks. If it sounds like an audiobook, that comes first. */
export function headingOf(question: Question): string {
  if (question.body.book) return "Is this an audiobook?";
  return question.why === "clip" ? "Is this only a clip?" : headings[kindOf(question)];
}

/** A single with a usable suggestion: it can be accepted without looking. */
export function hasSuggestion(question: Question): boolean {
  const { artist, title } = question.body.suggestion ?? {};
  return (
    !question.body.book &&
    kindOf(question) === "single" &&
    fileCount(question) === 1 &&
    Boolean(artist?.trim() && title?.trim())
  );
}

export interface Case {
  /** What the address carries: "12" for a question, "pile-3" for a group. */
  key: string;
  drop: number;
  /** One question, or the suggestions of one drop that can be accepted together. */
  questions: Question[];
  group: boolean;
  created: number;
}

/**
 * Turns the open questions into the cases of the queue. Two or more singles of
 * one drop that carry a suggestion become one case; everything else stands
 * alone. The oldest question decides a case's place.
 */
export function casesOf(questions: Question[]): Case[] {
  const piles = new Map<number, Question[]>();
  for (const question of questions) {
    if (hasSuggestion(question)) piles.set(question.drop, [...(piles.get(question.drop) ?? []), question]);
  }

  const cases: Case[] = [];
  const grouped = new Set<number>();
  for (const question of questions) {
    const pile = piles.get(question.drop);
    if (pile && pile.length >= 2 && hasSuggestion(question)) {
      if (grouped.has(question.drop)) continue;
      grouped.add(question.drop);
      cases.push({
        key: `pile-${question.drop}`,
        drop: question.drop,
        questions: pile,
        group: true,
        created: pile[0].created,
      });
    } else {
      cases.push({
        key: String(question.id),
        drop: question.drop,
        questions: [question],
        group: false,
        created: question.created,
      });
    }
  }
  return cases;
}

/** The case an address means. A question inside a group opens alone. */
export function findCase(cases: Case[], questions: Question[], key: string | null): Case | undefined {
  if (!key) return cases[0];
  const direct = cases.find((item) => item.key === key);
  if (direct) return direct;
  const question = questions.find((item) => String(item.id) === key);
  return question && { key, drop: question.drop, questions: [question], group: false, created: question.created };
}

/** The one-file questions of the same drop that a group leaves out. */
export function leftOut(group: Case, questions: Question[]): Question[] {
  const inside = new Set(group.questions.map((question) => question.id));
  return questions.filter(
    (question) => question.drop === group.drop && !inside.has(question.id) && fileCount(question) === 1,
  );
}

/** The questions drop by drop, in the order in which their first one came. */
export function byDrop(questions: Question[]): [number, Question[]][] {
  const drops = new Map<number, Question[]>();
  for (const question of questions) drops.set(question.drop, [...(drops.get(question.drop) ?? []), question]);
  return [...drops];
}

// --- candidates ------------------------------------------------------------

/** A length counts as different from this many seconds on. */
export const lengthTolerance = 3;

const rowsOf = (candidate: Candidate): CandidateRow[] => candidate.rows ?? [];

export interface Fit {
  files: number;
  fit: number;
  leftOver: number;
  missing: CandidateRow[];
  lengths: number;
}

export function fitOf(candidate: Candidate): Fit {
  const rows = rowsOf(candidate);
  const placed = rows.filter((row) => row.file && row.track);
  return {
    files: rows.filter((row) => row.file).length,
    fit: placed.length,
    leftOver: rows.filter((row) => row.file && !row.track).length,
    missing: rows.filter((row) => !row.file),
    lengths: placed.filter((row) => Math.abs(row.off) > lengthTolerance).length,
  };
}

/** "12 of your 13 files fit. 1 file is left over. Track 14 is missing." */
export function fitSentence(candidate: Candidate): string {
  const { files, fit, leftOver, missing, lengths } = fitOf(candidate);
  const parts: string[] = [];
  if (files === 0) parts.push("None of your files fit.");
  else if (leftOver === 0) parts.push(files === 1 ? "Your file fits." : `All ${files} files fit.`);
  else
    parts.push(
      `${fit} of your ${files} files fit.`,
      `${plural(leftOver, "file")} ${leftOver === 1 ? "is" : "are"} left over.`,
    );

  if (missing.length === 1) parts.push(`Track ${trackNumber(missing[0])} is missing.`);
  else if (missing.length > 1) parts.push(`${missing.length} tracks are missing.`);
  if (lengths) parts.push(`${plural(lengths, "length")} ${lengths === 1 ? "differs" : "differ"}.`);
  return parts.join(" ");
}

function trackNumber(row: CandidateRow): string {
  return row.disc && row.disc > 1 ? `${row.disc}-${row.track}` : String(row.track ?? "?");
}

/** "2009, CD, 14 tracks, Japan". */
export function candidateFacts(candidate: Candidate): string {
  return [candidate.date.slice(0, 4), candidate.format, plural(candidate.tracks, "track"), candidate.country]
    .filter(Boolean)
    .join(", ");
}

export interface Cell {
  same: boolean;
  /** What differs, in words. Empty when it's the same. */
  text: string;
  note?: string;
}

export interface MatrixRow {
  /** Path of your file, or nothing for the row of tracks you don't have. */
  file?: string;
  label: string;
  seconds?: number;
  cells: Cell[];
}

export type MatrixLine = { fold: MatrixRow[]; sentence: string } | { row: MatrixRow };

function cellFor(candidate: Candidate, file: string): Cell {
  const row = rowsOf(candidate).find((item) => item.file === file);
  if (!row?.track) return { same: false, text: "not on this edition" };
  const off = Math.abs(row.off) > lengthTolerance;
  if (row.names && !off) return { same: true, text: "" };

  const parts: string[] = [];
  if (!row.names && row.title) parts.push(`called “${row.title}”`);
  if (off && row.seconds) {
    const seconds = Math.round(Math.abs(row.off));
    parts.push(`${clock(row.seconds)}, yours is ${seconds} s ${row.off < 0 ? "shorter" : "longer"}`);
  }
  // The fingerprint disagrees although name and length agree.
  if (!parts.length) return row.ok ? { same: true, text: "" } : { same: false, text: "sounds different" };
  return { same: false, text: parts.join("; ") };
}

function missingCell(candidate: Candidate): Cell {
  const missing = fitOf(candidate).missing;
  if (!missing.length) return { same: true, text: "" };
  if (missing.length <= 2) {
    return {
      same: false,
      text: missing
        .map((row) => `${trackNumber(row)} ${row.title ?? ""}${row.seconds ? `, ${clock(row.seconds)}` : ""}`)
        .join("; "),
      note: missing.length === 1 ? "would be listed as a gap" : "would be listed as gaps",
    };
  }
  return {
    same: false,
    text: `${trackNumber(missing[0])} to ${trackNumber(missing[missing.length - 1])}, ${inWords(missing.length)} tracks`,
    note: "would be listed as gaps",
  };
}

/**
 * Your files against every candidate. `files` gives the order and the names
 * as they were dropped. Three or more rows in a row that are the same in all
 * candidates fold into one line.
 */
export function matrix(
  files: { path: string; title: string; duration: number }[],
  candidates: Candidate[],
): MatrixLine[] {
  const rows: MatrixRow[] = files.map((file) => ({
    file: file.path,
    label: file.title,
    seconds: file.duration,
    cells: candidates.map((candidate) => cellFor(candidate, file.path)),
  }));

  const lines: MatrixLine[] = [];
  let run: MatrixRow[] = [];
  const flush = () => {
    if (run.length >= 3)
      lines.push({ fold: run, sentence: foldSentence(rows.indexOf(run[0]) + 1, run.length, candidates.length) });
    else for (const row of run) lines.push({ row });
    run = [];
  };
  for (const row of rows) {
    if (row.cells.every((cell) => cell.same)) run.push(row);
    else {
      flush();
      lines.push({ row });
    }
  }
  flush();

  const missing = candidates.map(missingCell);
  if (missing.some((cell) => !cell.same)) lines.push({ row: { label: "no file", cells: missing } });
  return lines;
}

export function foldSentence(first: number, length: number, candidates: number): string {
  const all = candidates === 1 ? "" : candidates === 2 ? " in both" : ` in all ${inWords(candidates)}`;
  return `Files ${first} to ${first + length - 1} are the same${all}.`;
}

/** What a dropped file is called in a table: its title tag, or its name. */
export function fileTitle(file: { path: string; tags: { title?: string } }): string {
  return file.tags.title?.trim() || baseName(file.path);
}

/** The words of a rule: "Names containing (Wren Okafor vocal cover): artist Wren Okafor." */
export function ruleSentence(pattern: string, artist: string): string {
  return `Names containing ${pattern}: artist ${artist}, and the title is what's left of the name.`;
}
