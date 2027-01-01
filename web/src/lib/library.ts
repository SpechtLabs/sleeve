// What the library page knows about songs, without anything it draws.
import { plural } from "./format";
import type { Details, Fields, Home, Job, Retag, Song, SongTags } from "./types";

export const singles = "Singles";

/** Songs that share a folder: an album, or everything loose by one artist. */
export interface Album {
  dir: string;
  artist: string;
  /** The album, or "Singles". */
  name: string;
  year: string;
  single: boolean;
  songs: Song[];
}

export const isSingle = (tags: SongTags) => tags.album === singles && !tags.track;

const collator = new Intl.Collator("en", { sensitivity: "base", numeric: true });
const sortName = (name: string) => name.replace(/^the /i, "");
/** Sorts artists as a record shop does, without the article. */
export const byName = (a: string, b: string) =>
  collator.compare(sortName(a), sortName(b)) || (a < b ? -1 : a > b ? 1 : 0);

const inOrder = (a: Song, b: Song) =>
  (a.tags.disc ?? 0) - (b.tags.disc ?? 0) ||
  (a.tags.track ?? 0) - (b.tags.track ?? 0) ||
  collator.compare(a.tags.title, b.tags.title) ||
  (a.path < b.path ? -1 : 1);

/** The shelf: artists by name, their albums by year, their singles last. */
export function shelve(songs: Song[]): Album[] {
  const albums = new Map<string, Album>();
  for (const song of songs) {
    const album = albums.get(song.dir);
    if (album) album.songs.push(song);
    else
      albums.set(song.dir, {
        dir: song.dir,
        artist: song.tags.albumartist,
        name: song.tags.album,
        year: song.tags.year ?? "",
        single: isSingle(song.tags),
        songs: [song],
      });
  }
  for (const album of albums.values()) album.songs.sort(inOrder);
  return [...albums.values()].sort(
    (a, b) =>
      byName(a.artist, b.artist) ||
      Number(a.single) - Number(b.single) ||
      (a.year || "9999").localeCompare(b.year || "9999") ||
      collator.compare(a.name, b.name) ||
      (a.dir < b.dir ? -1 : 1),
  );
}

// --- faults ------------------------------------------------------------------

/** Strips everything in which two spellings of one name usually differ. */
export function plainName(name: string): string {
  const plain = name
    .normalize("NFD")
    .replace(/\p{M}/gu, "")
    .toLowerCase()
    .replace(/^the /, "")
    .replace(/&|\+/g, " and ")
    .replace(/ou/g, "o")
    .replace(/[^\p{L}\p{N}]/gu, "");
  return plain || name;
}

/** Artists with more than one spelling, the commonest one first. */
export function twins(songs: Song[]): { name: string; songs: number }[][] {
  const count = new Map<string, number>();
  for (const { tags } of songs) count.set(tags.albumartist, (count.get(tags.albumartist) ?? 0) + 1);
  const groups = new Map<string, { name: string; songs: number }[]>();
  for (const [name, n] of count) {
    const key = plainName(name);
    groups.set(key, [...(groups.get(key) ?? []), { name, songs: n }]);
  }
  return [...groups.values()]
    .filter((group) => group.length > 1)
    .map((group) => group.sort((a, b) => b.songs - a.songs || byName(a.name, b.name)))
    .sort((a, b) => byName(a[0].name, b[0].name));
}

export type FaultKey = "cover" | "year" | "spelling" | "number" | "stray" | "genre" | "damaged" | "found" | "home";

export const faultNames: Record<FaultKey, string> = {
  cover: "No cover",
  year: "No year",
  spelling: "Artist spelled two ways",
  number: "Track number missing or twice",
  stray: "Single that's also on an album",
  genre: "No genre",
  damaged: "Damaged",
  found: "New details",
  home: "Belongs to an album",
};

/** The songs with something missing or odd, by what it is. */
export function faults(songs: Song[]): Map<FaultKey, Set<string>> {
  const out = new Map<FaultKey, Set<string>>();
  const add = (key: FaultKey, song: Song) => {
    const set = out.get(key) ?? new Set();
    set.add(song.path);
    out.set(key, set);
  };
  const spelled = new Set(twins(songs).flatMap((group) => group.map(({ name }) => name)));
  const places = new Map<string, number>();
  const onAlbums = new Set<string>();
  const place = ({ dir, tags }: Song) => `${dir}\n${tags.disc || 1}\n${tags.track}`;
  const recording = ({ tags }: Song) => `${plainName(tags.artist)}\n${plainName(tags.title)}`;
  for (const song of songs) {
    if (isSingle(song.tags)) continue;
    places.set(place(song), (places.get(place(song)) ?? 0) + 1);
    onAlbums.add(recording(song));
  }
  for (const song of songs) {
    const { tags } = song;
    if (song.cover === false) add("cover", song);
    if (!tags.year) add("year", song);
    if (spelled.has(tags.albumartist)) add("spelling", song);
    if (!tags.genre) add("genre", song);
    if (song.damaged) add("damaged", song);
    if (song.found) add("found", song);
    if (song.home) add("home", song);
    if (isSingle(tags)) {
      if (onAlbums.has(recording(song))) add("stray", song);
    } else if (!tags.track || (places.get(place(song)) ?? 0) > 1) add("number", song);
  }
  return out;
}

/** Every word has to be somewhere in the song's names. Accents don't matter. */
export function search(songs: Song[], words: string): Song[] {
  const fold = (text: string) => text.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();
  const wanted = fold(words).split(/\s+/).filter(Boolean);
  if (!wanted.length) return songs;
  return songs.filter(({ tags }) => {
    const text = fold(`${tags.title}\n${tags.artist}\n${tags.albumartist}\n${tags.album}\n${tags.year ?? ""}`);
    return wanted.every((word) => text.includes(word));
  });
}

// --- editing -----------------------------------------------------------------

export type Field = Exclude<keyof Fields, "single">;
/** What a person typed, by field. A field that nobody touched isn't there. */
export type Draft = Partial<Record<Field, string>>;

export const fieldNames: Record<Field, string> = {
  title: "Title",
  artist: "Artist",
  albumartist: "Album artist",
  album: "Album",
  year: "Year",
  genre: "Genre",
  track: "Track",
  disc: "Disc",
};

export function fieldOf(song: Song, field: Field): string {
  if (field === "album" && isSingle(song.tags)) return "";
  const value = song.tags[field];
  return value ? String(value) : "";
}

/** The values that songs have in a field, the commonest first. */
export function valuesOf(songs: Song[], field: Field): string[] {
  const count = new Map<string, number>();
  for (const song of songs) count.set(fieldOf(song, field), (count.get(fieldOf(song, field)) ?? 0) + 1);
  return [...count].sort((a, b) => b[1] - a[1]).map(([value]) => value);
}

const tidy = (value: string) => value.trim().replace(/\s+/g, " ");

/** The songs that a draft changes. */
export function changed(songs: Song[], draft: Draft): Song[] {
  const fields = Object.entries(draft) as [Field, string][];
  return songs.filter((song) => fields.some(([field, value]) => fieldOf(song, field) !== tidy(value)));
}

export function retag(songs: Song[], draft: Draft): Retag[] {
  const set: Fields = {};
  for (const [field, typed] of Object.entries(draft) as [Field, string][]) {
    const value = tidy(typed);
    if (field === "track" || field === "disc") set[field] = Number.parseInt(value, 10) || 0;
    else if (field === "album" && !value) set.single = true;
    else set[field] = value;
  }
  return [{ songs: changed(songs, draft).map((song) => song.path), set }];
}

/** What's wrong with a draft before anybody sends it, or nothing. */
export function problemOf(draft: Draft): string | undefined {
  const year = draft.year?.trim();
  if (year && !/^\d{4}$/.test(year)) return "A year has four digits, like 1997.";
  for (const field of ["track", "disc"] as const) {
    const value = draft[field]?.trim();
    if (value && !/^\d{1,3}$/.test(value)) return `${fieldNames[field]} is a number.`;
  }
  for (const field of ["title", "artist", "albumartist"] as const)
    if (draft[field] !== undefined && !draft[field]?.trim()) return `${fieldNames[field]} can't be empty.`;
  return undefined;
}

export interface Difference {
  field: Field;
  from: string;
  to: string;
  songs: number;
}

/** Old and new values, for a look before anything is written. */
export function differences(songs: Song[], draft: Draft): Difference[] {
  return (Object.entries(draft) as [Field, string][]).flatMap(([field, typed]) => {
    const to = tidy(typed);
    return valuesOf(songs, field)
      .filter((from) => from !== to)
      .map((from) => ({ field, from, to, songs: songs.filter((song) => fieldOf(song, field) === from).length }));
  });
}

/** "Change year on 13 songs": the button says what it does. */
export function changeLabel(songs: Song[], draft: Draft): string {
  const count = changed(songs, draft).length;
  if (!count) return "Nothing changed yet";
  const names = (Object.keys(draft) as Field[])
    .filter((field) => differences(songs, { [field]: draft[field] }).length)
    .map((field) => fieldNames[field].toLowerCase());
  const what = names.length > 2 ? `${names.length} fields` : names.join(" and ");
  return `Change ${what} on ${plural(count, "song")}`;
}

/** Gives one artist's songs the other spelling, wherever it stands. */
export function respell(songs: Song[], from: string, to: string): Retag[] {
  const paths = (field: "artist" | "albumartist") =>
    songs.filter((song) => song.tags[field] === from).map((song) => song.path);
  return [
    { songs: paths("albumartist"), set: { albumartist: to } },
    { songs: paths("artist"), set: { artist: to } },
  ].filter((step) => step.songs.length);
}

/** Numbers songs from 1, in the order they stand in, on each disc. */
export function renumber(songs: Song[]): Retag[] {
  const next = new Map<number, number>();
  return songs.flatMap((song) => {
    const disc = song.tags.disc || 1;
    const track = (next.get(disc) ?? 0) + 1;
    next.set(disc, track);
    return song.tags.track === track ? [] : [{ songs: [song.path], set: { track } }];
  });
}

// --- details -----------------------------------------------------------------

/** "Rock, 124 BPM, relaxed, sad": what a song has, or could get. */
export const detailsOf = ({ genre, bpm, moods }: Details): string =>
  [genre, bpm && `${bpm} BPM`, ...(moods ?? [])].filter(Boolean).join(", ");

/** What sleeve found for songs, one line per tag, with the commonest values. */
export function finds(songs: Song[]): { name: string; songs: number; values: string[] }[] {
  const line = (name: string, valuesIn: (found: Details) => string[]) => {
    const count = new Map<string, number>();
    let some = 0;
    for (const { found } of songs) {
      const values = found ? valuesIn(found) : [];
      if (values.length) some += 1;
      for (const value of values) count.set(value, (count.get(value) ?? 0) + 1);
    }
    return { name, songs: some, values: [...count].sort((a, b) => b[1] - a[1]).map(([value]) => value) };
  };
  const tempos = songs.flatMap(({ found }) => found?.bpm ?? []).sort((a, b) => a - b);
  const [slow, fast] = [tempos[0], tempos.at(-1)];
  return [
    line("Genre", ({ genre }) => (genre ? [genre] : [])),
    {
      name: "Tempo",
      songs: tempos.length,
      values: tempos.length ? [slow === fast ? `${slow} BPM` : `${slow} to ${fast} BPM`] : [],
    },
    line("Mood", ({ moods }) => moods ?? []),
  ].filter(({ songs: some }) => some > 0);
}

/** What the job in the background has done, or why it stopped. */
export function jobEnd(job: Job): string {
  const songs = plural(job.changed, "song");
  const did =
    job.kind === "details"
      ? `Wrote the details of ${songs}.`
      : `Moved ${songs} to ${job.changed === 1 ? "its album" : "their albums"}.`;
  const left = job.total - job.done;
  const rest = left > 0 ? ` ${left === 1 ? "1 is" : `${left.toLocaleString("en")} are`} left.` : "";
  const failed = job.failed ? ` ${plural(job.failed, "song")} didn't work and stayed as before.` : "";
  return did + failed + rest;
}

/** "Low Sun Motel (2006)": where a single belongs. */
export const homeOf = ({ album, year }: Home): string => (year ? `${album} (${year})` : album);

/** The albums that singles would move to, the ones with the most songs first. */
export function homes(songs: Song[]): { name: string; songs: number }[] {
  const count = new Map<string, number>();
  for (const { home } of songs) {
    if (!home) continue;
    const name = `${home.artist}: ${homeOf(home)}`;
    count.set(name, (count.get(name) ?? 0) + 1);
  }
  return [...count]
    .map(([name, n]) => ({ name, songs: n }))
    .sort((a, b) => b.songs - a.songs || byName(a.name, b.name));
}

// --- moving ------------------------------------------------------------------

export interface Move {
  steps: Retag[];
  /** What letting go does, in words. */
  says: string;
}

const named = (songs: Song[]) => (songs.length === 1 ? `“${songs[0].tags.title}”` : plural(songs.length, "song"));

/** Works out what happens when songs land on an album, or before one of its songs. */
export function move(songs: Song[], album: Album, before?: Song): Move {
  const moving = new Set(songs.map((song) => song.path));
  const nothing = (says: string): Move => ({ steps: [], says });
  if (!songs.length || (before && moving.has(before.path))) return nothing("They're here already");

  if (album.single) {
    const off = songs.filter((song) => !isSingle(song.tags));
    if (!off.length) return nothing(`${named(songs)} ${songs.length === 1 ? "is a single" : "are singles"} already`);
    return {
      steps: [{ songs: off.map((song) => song.path), set: { single: true } }],
      says: off.length === 1 ? `${named(off)} becomes a single` : `${named(off)} become singles`,
    };
  }

  const stay = album.songs.filter((song) => !moving.has(song.path));
  const at = before ? stay.findIndex((song) => song.path === before.path) : stay.length;
  if (songs.every((song) => song.dir === album.dir)) return reorder(songs, album, stay, at, before);

  const host = stay[0] ?? album.songs[0];
  const neighbor = before ?? stay.at(-1) ?? host;
  const disc = neighbor.tags.disc || 1;
  const same = (song: Song) => (song.tags.disc || 1) === disc;
  const base = stay.slice(0, at).filter(same).at(-1)?.tags.track ?? 0;
  const steps: Retag[] = [
    {
      songs: songs.map((song) => song.path),
      set: {
        album: host.tags.album,
        albumartist: host.tags.albumartist,
        year: host.tags.year ?? "",
        ...(neighbor.tags.disc ? { disc: neighbor.tags.disc } : {}),
      },
    },
    ...songs.map((song, index) => ({ songs: [song.path], set: { track: base + index + 1 } })),
  ];
  const bare = songs.filter((song) => !song.tags.genre);
  if (bare.length && host.tags.genre)
    steps.push({ songs: bare.map((song) => song.path), set: { genre: host.tags.genre } });
  // Whatever stands behind them makes room, and only as much as it has to.
  let last = base + songs.length;
  for (const song of stay.slice(at).filter(same)) {
    const track = Math.max(song.tags.track ?? 0, last + 1);
    if (track !== song.tags.track) steps.push({ songs: [song.path], set: { track } });
    last = track;
  }
  const from = base + 1;
  const to = base + songs.length;
  return {
    steps,
    says:
      songs.length === 1
        ? `${named(songs)} becomes track ${from} of ${album.name}`
        : `${named(songs)} become tracks ${from} to ${to} of ${album.name}`,
  };
}

/** Within an album the same numbers are dealt out again, so no gap appears or vanishes. */
function reorder(songs: Song[], album: Album, stay: Song[], at: number, before?: Song): Move {
  if (!before) return { steps: [], says: `${named(songs)} ${songs.length === 1 ? "is" : "are"} on this album already` };
  const disc = before.tags.disc || 1;
  if (songs.some((song) => (song.tags.disc || 1) !== disc))
    return { steps: [], says: "Change the disc in the fields to move songs between discs" };
  const same = (song: Song) => (song.tags.disc || 1) === disc;
  const order = [...stay.slice(0, at), ...songs, ...stay.slice(at)].filter(same);
  const numbers = album.songs.filter(same).map((song) => song.tags.track ?? 0);
  const usable = numbers.every((track, index) => track > (index ? numbers[index - 1] : 0));
  const steps = order.flatMap((song, index) => {
    const track = usable ? numbers[index] : index + 1;
    return song.tags.track === track ? [] : [{ songs: [song.path], set: { track } }];
  });
  const first = order.indexOf(songs[0]);
  const track = usable ? numbers[first] : first + 1;
  if (!steps.length) return { steps, says: `${named(songs)} ${songs.length === 1 ? "is" : "are"} here already` };
  return {
    steps,
    says:
      songs.length === 1
        ? `${named(songs)} becomes track ${track}`
        : `${named(songs)} become tracks ${track} to ${track + songs.length - 1}`,
  };
}

/** Follows songs to their new names. */
export function follow(paths: Iterable<string>, moved: [string, string][]): Set<string> {
  const to = new Map(moved);
  return new Set([...paths].map((path) => to.get(path) ?? path));
}

// --- comparing ---------------------------------------------------------------

const comparedFields = ["title", "artist", "album", "albumartist", "year", "track", "disc"] as const;

/** The fields in which a song differs from what MusicBrainz says. */
export function disagreements(song: Song, tags: SongTags): Field[] {
  const other: Song = { ...song, tags };
  return comparedFields.filter((field) => {
    const [mine, theirs] = [fieldOf(song, field), fieldOf(other, field)];
    return mine !== theirs && !(field === "disc" && (mine || "1") === (theirs || "1"));
  });
}
