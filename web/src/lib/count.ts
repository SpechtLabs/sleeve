import { plural } from "./format";
import type { Drop } from "./types";

export type TermKey = "shelved" | "book" | "waiting" | "known" | "attic" | "undone" | "working" | "paused" | "stopped";

export interface Term {
  key: TermKey;
  count: number;
  label: string;
  /** Where these files are. */
  href?: string;
}

export interface Count {
  total: number;
  terms: Term[];
  /** "6 other files (.jpg, .txt) weren't opened. They're in the attic." */
  others: string;
}

// The order never changes, so that two drops can be compared at a glance.
const order: { key: TermKey; label: string; href?: string }[] = [
  { key: "shelved", label: "shelved", href: "/history" },
  { key: "book", label: "in your audiobooks", href: "/history" },
  { key: "waiting", label: "waiting for you", href: "/inbox" },
  { key: "known", label: "already on your shelf" },
  { key: "attic", label: "in the attic", href: "/attic" },
  { key: "undone", label: "taken back" },
  { key: "working", label: "still working" },
  { key: "paused", label: "paused" },
  { key: "stopped", label: "stopped, safe in incoming" },
];

/**
 * The line that always adds up. `announced` is the number of files the page
 * itself sent ahead for an upload, because the server counts nothing while it
 * receives.
 */
export function countOf(drop: Drop, announced = 0): Count {
  const by = drop.count ?? {};
  const unfinished = by.new ?? 0;
  const stopped = drop.state === "failed" || drop.state === "canceled";
  const paused = isPaused(drop);
  const raw: Record<TermKey, number> = {
    shelved: by.shelved ?? 0,
    book: by.book ?? 0,
    waiting: by.asked ?? 0,
    known: by.known ?? 0,
    attic: by.attic ?? 0,
    undone: by.undone ?? 0,
    working: stopped || paused ? 0 : unfinished,
    paused: paused ? unfinished : 0,
    stopped: stopped ? unfinished : 0,
  };
  if (drop.state === "receiving" && drop.files === 0) raw.working = announced;

  const terms = order.filter(({ key }) => raw[key] > 0).map((term) => ({ ...term, count: raw[term.key] }));
  const total = terms.reduce((sum, term) => sum + term.count, 0);
  return { total, terms, others: othersSentence(drop.others) };
}

/** Waiting with a reason: sleeve will go on by itself, for example when MusicBrainz answers again. */
export function isPaused(drop: Pick<Drop, "state" | "message">): boolean {
  return drop.state === "waiting" && Boolean(drop.message);
}

export function othersSentence(others: Record<string, number> | null | undefined): string {
  const kinds = Object.entries(others ?? {}).filter(([, count]) => count > 0);
  const total = kinds.reduce((sum, [, count]) => sum + count, 0);
  if (!total) return "";
  const names = kinds
    .sort((a, b) => b[1] - a[1])
    .slice(0, 4)
    .map(([extension]) => extension || "no extension")
    .join(", ");
  return `${plural(total, "other file")} (${names}) ${total === 1 ? "wasn't opened. It's" : "weren't opened. They're"} in the attic.`;
}

/** The count as one sentence, for screen readers and the shopping list. */
export function countSentence(count: Count): string {
  if (!count.total) return "No audio files yet";
  return `${plural(count.total, "file")} = ${count.terms.map((term) => `${term.count} ${term.label}`).join(" + ")}`;
}
