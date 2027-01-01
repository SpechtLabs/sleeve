// An invented library that can be changed, so that the Library page can be tried
// without a sleeve behind it. Names are made the way internal/library makes them,
// near enough.
import type { Details, Effect, Home, Linked, Retag, Song, SongTags } from "../src/lib/types.ts";

type Row = [artist: string, album: string, year: number, genre: string, codec: string, cover: boolean, songs: string[]];

const albums: Row[] = [
  [
    "Harbour Static",
    "Night Ferry Timetable",
    2014,
    "Indie",
    "mp3",
    true,
    [
      "Slip way",
      "Crossing at Four",
      "Lanterns",
      "Low Water",
      "harbour lights",
      "Timetable",
      "The Last Bouy",
      "Gangway",
    ],
  ],
  [
    "Harbour Static",
    "Breakwater",
    2017,
    "Indie",
    "flac",
    true,
    ["Pilot Boat", "Breakwater", "Fathoms", "Undertow", "Sandbar", "Morning Gate"],
  ],
  ["Harbor Static", "Lanterns EP", 2011, "Indie", "mp3", false, ["Lanterns (demo)", "Foghorn", "Small Hours"]],
  [
    "Kiln & Tide",
    "Understudy",
    2019,
    "Folk",
    "flac",
    true,
    ["Understudy", "Clay", "Second Firing", "Kiln Song", "Tideline", "Ash Glaze", "Quiet Hands"],
  ],
  [
    "Odile Marrow",
    "Glasshouse Weather",
    2019,
    "Dream pop",
    "flac",
    true,
    ["Tidewrack", "Slow Water", "Paper Lantern", "Last Ferry", "Condensation", "Weather Glass", "Pale Garden"],
  ],
  [
    "Odile Marrow",
    "Cold Frames",
    0,
    "Dream pop",
    "flac",
    true,
    ["Hoarfrost", "Cold Frames", "Seedlings", "February", "Thaw"],
  ],
  [
    "The Paper Meridians",
    "Low Sun Motel",
    2006,
    "Alt-country",
    "flac",
    true,
    ["Vacancy", "Low Sun Motel", "Ice Machine", "Room 14", "Checkout", "Highway Shoulder"],
  ],
  [
    "Tolliver Finch",
    "Signal Fires",
    2003,
    "Rock",
    "mp3",
    true,
    ["Signal Fires", "Beacon", "Hilltop", "Smoke by Day", "Watchman", "Embers", "Relay"],
  ],
  [
    "Tolliver Finch",
    "Borrowed Coat",
    2008,
    "Rock",
    "mp3",
    false,
    ["Borrowed Coat", "Lapel", "Loose Thread", "Two Buttons"],
  ],
  [
    "Vesper Lanes",
    "Salt Year",
    2009,
    "Electronic",
    "flac",
    true,
    ["The Long Field", "Ninety Days", "Understorey", "Pilot Whale", "Closing the Gate", "Causeway"],
  ],
  [
    "Vesper Lanes",
    "Evening Standard",
    2013,
    "electronic",
    "flac",
    true,
    ["Evening Standard", "Streetlight", "Arcade", "Night Bus", "Terminus"],
  ],
];
const loose: [string, string, number][] = [
  ["Odile Marrow", "Tidewrack", 2019],
  ["Wren Okafor", "Lanterns (vocal cover)", 2015],
  ["Wren Okafor", "Night Bus (vocal cover)", 0],
  ["Tolliver Finch", "Relay", 2003],
  ["Kiln & Tide", "Ember Days", 2020],
];
/** What the invented MusicBrainz writes differently. */
const rightTitles: Record<string, string> = {
  "Slip way": "Slipway",
  "harbour lights": "Harbour Lights",
  "The Last Bouy": "The Last Buoy",
};

const safe = (name: string) =>
  name
    .replace(/[/\\]/g, "-")
    .replace(/[:*?"<>|]/g, "")
    .trim() || "_";
const single = (tags: SongTags) => tags.album === "Singles" && !tags.track;
const folder = (tags: SongTags) =>
  `${safe(tags.albumartist)}/${single(tags) ? "Singles" : safe(tags.album + (tags.year ? ` (${tags.year})` : ""))}`;
const pathOf = (tags: SongTags, extension: string) => {
  const disc = (tags.disctotal ?? 0) > 1 ? `${tags.disc}-` : "";
  const number = tags.track ? `${disc}${String(tags.track).padStart(2, "0")} - ` : "";
  return `${folder(tags)}/${number}${safe(tags.title)}${extension}`;
};

/** What the invented archives know, by album artist. */
const known: Record<string, Details> = {
  "Vesper Lanes": { bpm: 124, moods: ["danceable", "party"] },
  "Odile Marrow": { genre: "Dream pop", bpm: 86, moods: ["relaxed", "sad"] },
  "Wren Okafor": { genre: "Indie", bpm: 101 },
};
function foundFor(tags: SongTags, n: number): Details | undefined {
  const all = known[tags.albumartist.replace(/ \d+$/, "")];
  if (!all) return undefined;
  const { genre, bpm, moods } = all;
  return { genre: tags.genre ? undefined : genre, bpm: bpm && bpm + ((n * 7) % 19), moods };
}

/** Writes what was found into songs. */
export function writeDetails(songs: Song[], paths: string[]): { songs: Song[]; effect: Effect } {
  const chosen = new Set(paths);
  let count = 0;
  const next = songs.map((song) => {
    if (!song.found || !chosen.has(song.path)) return song;
    count += 1;
    const { genre, ...rest } = song.found;
    return { ...song, tags: { ...song.tags, ...rest, ...(genre ? { genre } : {}) }, found: undefined };
  });
  return { songs: next, effect: { songs: count, folders: [], paths: [], notes: [] } };
}

const albumsOf: Record<string, Home> = {
  "Ember Days": { artist: "", album: "Paper Lighthouse", year: "2014", disc: 1, track: 4 },
};

/** The album of a single, for some of them. */
function homeFor(tags: SongTags): Home | undefined {
  const home = tags.album === "Singles" ? albumsOf[tags.title] : undefined;
  return home && { ...home, artist: tags.albumartist };
}

/** Moves singles to the albums that were found. */
export function moveHome(songs: Song[], paths: string[]): { songs: Song[]; effect: Effect } {
  const chosen = new Set(paths);
  const moves: [string, string][] = [];
  const next = songs.map((song) => {
    const { home } = song;
    if (!home || !chosen.has(song.path)) return song;
    const tags = {
      ...song.tags,
      albumartist: home.artist,
      album: home.album,
      year: home.year,
      disc: home.disc,
      track: home.track,
    };
    const path = pathOf(tags, song.codec === "flac" ? ".flac" : ".mp3");
    moves.push([song.path, path]);
    return { ...song, tags, path, dir: folder(tags), home: undefined };
  });
  return { songs: next, effect: { songs: moves.length, folders: [], paths: moves, notes: [] } };
}

/** Makes a library of a few dozen songs, or of thousands with a copy count. */
export function makeLibrary(copies = 1): Song[] {
  const songs: Song[] = [];
  const add = (tags: SongTags, codec: string, cover: boolean) => {
    const n = songs.length;
    const path = pathOf(tags, codec === "flac" ? ".flac" : ".mp3");
    const duration = 150 + ((n * 37) % 160);
    songs.push({
      path,
      dir: folder(tags),
      tags,
      found: foundFor(tags, n),
      home: homeFor(tags),
      codec,
      cover,
      duration,
      size: Math.round(duration * (codec === "flac" ? 110_000 : 40_000)),
      rate: 44_100,
      bits: codec === "flac" ? 16 : undefined,
      bitrate: codec === "flac" ? 880 : 320,
      damaged: tags.title === "Watchman" || undefined,
    });
  };
  for (let copy = 0; copy < copies; copy++) {
    const mark = copy ? ` ${copy + 1}` : "";
    for (const [artist, album, year, genre, codec, cover, titles] of albums)
      titles.forEach((title, index) => {
        const name = artist + mark;
        add(
          {
            title,
            artist: title === "Fathoms" ? `${name} feat. Wren Okafor` : name,
            albumartist: name,
            album,
            year: year ? String(year) : undefined,
            genre,
            track: index + 1,
            tracktotal: titles.length,
            disc: 1,
            disctotal: 1,
            release: album === "Borrowed Coat" ? undefined : "0f0f0f0f-0000-4000-8000-000000000000",
          },
          codec,
          cover,
        );
      });
    for (const [artist, title, year] of loose)
      add(
        {
          title,
          artist: artist + mark,
          albumartist: artist + mark,
          album: "Singles",
          year: year ? String(year) : undefined,
        },
        "mp3",
        title !== "Ember Days",
      );
  }
  return songs;
}

/** Applies steps to a library, or says why not. */
export function edit(songs: Song[], steps: Retag[]): { songs: Song[]; effect: Effect } | string {
  const next = new Map(songs.map((song) => [song.path, { ...song, tags: { ...song.tags } }]));
  for (const { songs: paths, set } of steps)
    for (const path of paths) {
      const song = next.get(path);
      if (!song) return `“${path}” isn't in the library any more. Reload the page.`;
      const { single: off, ...tags } = set;
      Object.assign(song.tags, tags);
      if (off)
        Object.assign(song.tags, {
          album: "Singles",
          track: undefined,
          disc: undefined,
          albumartist: song.tags.artist,
        });
    }
  const effect: Effect = { songs: 0, folders: [], paths: [], notes: [] };
  const taken = new Set<string>();
  const result: Song[] = [];
  for (const before of songs) {
    const song = next.get(before.path) as Song;
    if (JSON.stringify(song.tags) !== JSON.stringify(before.tags)) {
      effect.songs++;
      song.path = pathOf(song.tags, before.path.slice(before.path.lastIndexOf(".")));
      song.dir = folder(song.tags);
    }
    if (taken.has(song.path.toLowerCase()))
      return `“${song.tags.album}” already has a file named “${song.path.split("/").pop()}”. Give one of them another title or number.`;
    taken.add(song.path.toLowerCase());
    if (song.path !== before.path) effect.paths.push([before.path, song.path]);
    if (song.dir !== before.dir) {
      const way = effect.folders.find(({ from, to }) => from === before.dir && to === song.dir);
      if (way) way.songs++;
      else effect.folders.push({ from: before.dir, to: song.dir, songs: 1 });
    }
    result.push(song);
  }
  return effect.songs ? { songs: result, effect } : "Nothing would change.";
}

export function compare(songs: Song[], paths: string[], link: string): Linked | string {
  const kind = link.match(/musicbrainz\.org\/(release|recording)\//)?.[1] as Linked["kind"] | undefined;
  if (!kind) return "That isn't a MusicBrainz release or recording link.";
  if (kind === "recording" && paths.length > 1) return "A recording fits one song only. Paste a link to a release.";
  const mine = songs.filter((song) => paths.includes(song.path));
  if (!mine.length) return "Pick the songs first.";
  const { tags } = mine[0];
  return {
    id: "0f0f0f0f-0000-4000-8000-000000000000",
    kind,
    title: kind === "release" ? tags.album : (rightTitles[tags.title] ?? tags.title),
    artist: tags.albumartist,
    year: tags.year || "2016",
    missing: kind === "release" ? ["Night Ferry (reprise)"] : [],
    songs: mine.map((song, index) => ({
      path: song.path,
      fits: song.tags.title !== "Gangway",
      off: song.tags.title === "Gangway" ? 41.2 : ((index * 7) % 3) - 1,
      tags: { ...song.tags, title: rightTitles[song.tags.title] ?? song.tags.title, year: song.tags.year || "2016" },
    })),
  };
}
