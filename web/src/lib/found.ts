import { plural } from "./format";
import { splitTitle } from "./history";
import type { Found } from "./types";

function withYear(name: string, year?: string): string {
  return year && !name.includes(`(${year})`) ? `${name} (${year})` : name;
}

/** The two lines of a spine, and what its drawn cover depends on. */
export function foundName(found: Found): { who: string; what: string; seed: string } {
  if (!found.artist) {
    const { who, what } = splitTitle(found.title);
    return { who: who || what, what: who ? what : "", seed: found.title };
  }
  const album = found.files > 1;
  return {
    who: found.artist,
    what: album ? withYear(found.title, found.year) : found.title,
    seed: found.dir || `${found.artist} - ${found.title}`,
  };
}

/** Where the music is now, in one sentence. */
export function foundWhere(found: Found): string {
  if (found.state === "asked") return "Waiting for you in the inbox";
  if (found.files > 1) {
    const tracks = plural(found.files, "track");
    if (found.state === "shelved") return `Shelved, ${tracks}`;
    if (found.state === "known") return `Already on your shelf, ${tracks}`;
    return `Your shelf has these ${tracks} in the same or better quality`;
  }
  const place = found.album ? `on ${withYear(found.album, found.year)}` : "as a single";
  if (found.state === "shelved") return `Shelved ${place}`;
  if (found.state === "known") return `Already on your shelf, ${place}`;
  return `Your shelf has it in the same or better quality, ${place}`;
}

/** Where the picture is: the folder's own, else the one inside the song. Singles share a folder, so only the song has one. */
export function foundCover({ dir, path }: Found): string | undefined {
  const query = new URLSearchParams();
  if (dir) query.set("dir", dir);
  if (path) query.set("track", path);
  return query.size ? `/api/cover?${query}` : undefined;
}
