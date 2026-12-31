import { codecName, dayName, plural, size, when } from "./format";
import type { Change } from "./types";

/** "Artist - Album" as the server titles things, split for a spine. */
export function splitTitle(title: string): { who: string; what: string } {
  const at = title.indexOf(" - ");
  return at > 0 ? { who: title.slice(0, at), what: title.slice(at + 3) } : { who: "", what: title };
}

const kindWords: Record<Change["kind"], string> = {
  added: "Shelved.",
  replaced: "Replaced a copy on your shelf.",
  filled: "Filled gaps in an album you had.",
  aside: "Went to the attic. Your shelf stayed as it was.",
  restored: "Put back from the attic.",
  undo: "Taken back by you.",
  edited: "Changed by you.",
  ids: "Got a permanent ID.",
  book: "Went to your audiobooks.",
};

/** The one line under a spine: the first piece of evidence, or what kind of change it was. */
export function summary(change: Change): string {
  return change.evidence?.[0] ?? kindWords[change.kind] ?? "";
}

/** "11 tracks, FLAC". */
export function meta(change: Change): string {
  if (change.edited) return plural(change.edited, "song");
  if (change.books) return plural(change.books, "file");
  const tracks = change.added ?? [];
  if (!tracks.length) {
    const aside = change.attic ?? [];
    return aside.length
      ? `${plural(aside.length, "file")}, ${size(aside.reduce((sum, entry) => sum + entry.size, 0))}`
      : "";
  }
  const codecs = [...new Set(tracks.map((track) => codecName(track.file.codec)))];
  return `${plural(tracks.length, "track")}, ${codecs.join(" and ")}`;
}

/** What taking a change back will do, said before the button is pressed. */
export function undoEffect(change: Change): string {
  const added = change.added?.length ?? 0;
  const removed = change.removed?.length ?? 0;
  const aside = change.attic?.length ?? 0;
  const back = change.emptied?.length ?? 0;
  if (change.edited)
    return `Writes the old tags${aside ? " and covers" : ""} back to ${change.edited === 1 ? "this song" : `these ${change.edited} songs`} and gives every file its old name.`;
  if (change.books)
    return `Brings ${change.books === 1 ? "this file" : `these ${change.books} files`} back to the inbox, where you say what it is.`;
  const parts: string[] = [];
  if (added) parts.push(`moves ${added === 1 ? "this file" : `these ${added} files`} to the attic`);
  if (removed) parts.push(`puts back the ${plural(removed, "track")} it replaced`);
  if (!added && aside) parts.push(`brings ${plural(aside, "file")} back from the attic to the inbox`);
  if (back && !removed) parts.push(`returns ${plural(back, "copy", "copies")} to the attic`);
  const text = parts.length ? parts.join(" and ") : "puts things back the way they were before";
  const sharing = change.shared?.sent
    ? " AcoustID keeps what sleeve already told it."
    : change.shared?.waiting
      ? " Nothing goes to AcoustID then."
      : "";
  return `${text.charAt(0).toUpperCase()}${text.slice(1)}.${sharing}`;
}

/** What happens to matches that you made by hand, or nothing if they stay here. */
export function sharingLine(change: Change, now = Date.now()): { title: string; text: string } | undefined {
  const { waiting = 0, sent = 0, due = 0, sentAt = 0 } = change.shared ?? {};
  if (change.undone && !sent) return undefined;
  if (sent)
    return {
      title: "Shared with AcoustID.",
      text: `Told it what ${sent === 1 ? "this song is" : `${sent} of these songs are`}, ${when(sentAt)}.`,
    };
  if (!waiting) return undefined;
  const hours = Math.max(1, Math.round((due * 1000 - now) / 3_600_000));
  return {
    title: "Goes to AcoustID.",
    text: `${waiting === 1 ? "Your match is" : `${waiting} of your matches are`} new there. sleeve sends ${waiting === 1 ? "it" : "them"} ${due * 1000 <= now ? "soon" : `in ${plural(hours, "hour")}`}, unless you undo this.`,
  };
}

export interface Day {
  name: string;
  drops: { drop: number; changes: Change[] }[];
}

/** Newest first, by day and then by the drop that caused them. */
export function byDay(changes: Change[], now = Date.now()): Day[] {
  const days: Day[] = [];
  for (const change of changes) {
    const name = dayName(change.created, now);
    let day = days[days.length - 1];
    if (day?.name !== name) {
      day = { name, drops: [] };
      days.push(day);
    }
    let group = day.drops.find((item) => item.drop === change.drop);
    if (!group) {
      group = { drop: change.drop, changes: [] };
      day.drops.push(group);
    }
    group.changes.push(change);
  }
  return days;
}

const atticReasons: Record<string, string> = {
  replaced: "Replaced by a better copy of the same music.",
  worse: "Your shelf already has this in the same or better quality.",
  duplicate: "Same audio as another file of the same drop, which was kept.",
  known: "Exactly this file is on your shelf already.",
  same: "Exactly this file is on your shelf already.",
  discarded: "You discarded it from the inbox.",
  undone: "You took its import back.",
  cover: "An old cover. Undo the change in History to bring it back.",
  "not-music": "Not music. It came along in a drop and wasn't opened.",
};

/** Why a copy is in the attic. The server sends a short code; an unknown one is shown as it is. */
export function atticReason(why: string): string {
  return atticReasons[why] ?? why;
}
