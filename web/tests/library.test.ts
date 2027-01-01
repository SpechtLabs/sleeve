import { describe, expect, it } from "vitest";
import {
  changed,
  changeLabel,
  detailsOf,
  differences,
  disagreements,
  faults,
  fieldOf,
  finds,
  follow,
  homes,
  jobEnd,
  move,
  plainName,
  problemOf,
  renumber,
  respell,
  retag,
  search,
  shelve,
  twins,
  valuesOf,
} from "@/lib/library";
import type { Retag, Song, SongTags } from "@/lib/types";
import { edit, makeLibrary, moveHome } from "../mock/library";

const song = (tags: Partial<SongTags> & { title: string }, more: Partial<Song> = {}): Song => {
  const all: SongTags = {
    artist: "Odile Marrow",
    albumartist: "Odile Marrow",
    album: "Cold Frames",
    year: "2021",
    genre: "Folk",
    ...tags,
  };
  const dir = `${all.albumartist}/${all.album}`;
  return {
    path: `${dir}/${all.disc ?? 1}-${all.track ?? 0} ${all.title}`,
    dir,
    tags: all,
    codec: "flac",
    size: 1,
    duration: 100,
    rate: 44100,
    bitrate: 900,
    ...more,
  };
};
const single = (title: string, more: Partial<SongTags> = {}) => song({ title, album: "Singles", ...more });
const row = (...titles: string[]) => titles.map((title, index) => song({ title, track: index + 1 }));
const albumOf = (songs: Song[]) => shelve(songs)[0];
/** The titles in the order of their new numbers. */
const numbered = (songs: Song[], steps: Retag[]) => {
  const tags = new Map(songs.map((each) => [each.path, { ...each.tags }]));
  for (const { songs: paths, set } of steps) for (const path of paths) Object.assign(tags.get(path) as SongTags, set);
  return [...tags.values()]
    .sort((a, b) => (a.track ?? 0) - (b.track ?? 0))
    .map((each) => `${each.track} ${each.title}`);
};

describe("new details", () => {
  const a = song({ title: "a" }, { found: { genre: "Dream Pop", bpm: 96, moods: ["relaxed", "sad"] } });
  const b = song({ title: "b" }, { found: { bpm: 96 } });
  const c = song({ title: "c" });

  it("are listed per song and summed up for several", () => {
    expect(detailsOf(a.found ?? {})).toBe("Dream Pop, 96 BPM, relaxed, sad");
    expect(detailsOf({})).toBe("");
    expect([...(faults([a, b, c]).get("found") ?? [])]).toEqual([a.path, b.path]);
    expect(finds([a, b, c])).toEqual([
      { name: "Genre", songs: 1, values: ["Dream Pop"] },
      { name: "Tempo", songs: 2, values: ["96 BPM"] },
      { name: "Mood", songs: 1, values: ["relaxed", "sad"] },
    ]);
    expect(finds([a, song({ title: "d" }, { found: { bpm: 140 } })])[1].values).toEqual(["96 to 140 BPM"]);
    expect(finds([c])).toEqual([]);
  });
});

describe("the shelf", () => {
  it("sorts artists without their article, albums by year and singles last", () => {
    const shelf = shelve([
      song({ title: "a", albumartist: "The Paper Meridians" }),
      single("b"),
      song({ title: "c", album: "Later", year: "2023" }),
      song({ title: "d", album: "Undated", year: undefined }),
      song({ title: "e" }),
      song({ title: "f", albumartist: "Quill" }),
    ]);
    expect(shelf.map((album) => album.dir)).toEqual([
      "Odile Marrow/Cold Frames",
      "Odile Marrow/Later",
      "Odile Marrow/Undated",
      "Odile Marrow/Singles",
      "The Paper Meridians/Cold Frames",
      "Quill/Cold Frames",
    ]);
  });

  it("orders songs by disc and number", () => {
    const songs = [
      song({ title: "x", disc: 2, track: 1 }),
      song({ title: "y", disc: 1, track: 10 }),
      song({ title: "z", disc: 1, track: 9 }),
    ];
    expect(albumOf(songs).songs.map((each) => each.tags.title)).toEqual(["z", "y", "x"]);
  });

  it("finds songs by words from any name, whatever the accents", () => {
    const songs = [song({ title: "Déjà vu" }), song({ title: "Thaw" })];
    expect(search(songs, "deja MARROW 2021")).toEqual([songs[0]]);
    expect(search(songs, "deja finch")).toEqual([]);
    expect(search(songs, "  ")).toBe(songs);
  });
});

describe("faults", () => {
  it("knows two spellings of one artist, and lets different ones be", () => {
    for (const [a, b] of [
      ["Harbour Static", "Harbor Static"],
      ["blink-182", "Blink 182"],
      ["The Cure", "Cure"],
      ["Kiln & Tide", "Kiln and Tide"],
      ["Björk", "Bjork"],
    ])
      expect(plainName(a)).toBe(plainName(b));
    expect(plainName("東京事変")).not.toBe(plainName("椎名林檎"));
    expect(plainName("!!!")).toBe("!!!");
    expect(
      twins([
        song({ title: "a", albumartist: "Bjork" }),
        song({ title: "b", albumartist: "Björk" }),
        song({ title: "c", albumartist: "Björk" }),
      ]),
    ).toEqual([
      [
        { name: "Björk", songs: 2 },
        { name: "Bjork", songs: 1 },
      ],
    ]);
  });

  it("counts what's missing, and says nothing about what it doesn't know", () => {
    const a = song({ title: "a", track: 1 }, { cover: false });
    const b = song({ title: "b", track: 1, year: undefined }, { cover: true, path: "b" });
    const c = song({ title: "c", genre: undefined }, { damaged: true });
    const d = single("A");
    const found = faults([a, b, c, d]);
    expect([...(found.get("cover") ?? [])]).toEqual([a.path]);
    expect([...(found.get("year") ?? [])]).toEqual([b.path]);
    expect([...(found.get("number") ?? [])]).toEqual([a.path, b.path, c.path]);
    expect([...(found.get("genre") ?? [])]).toEqual([c.path]);
    expect([...(found.get("damaged") ?? [])]).toEqual([c.path]);
    expect([...(found.get("stray") ?? [])]).toEqual([d.path]);
    expect(found.has("spelling")).toBe(false);
  });
});

describe("editing", () => {
  const songs = [...row("Hoarfrost", "Thaw"), single("Ember Days", { year: undefined })];

  it("writes only what was touched, and only where it differs", () => {
    const draft = { year: " 2021 " };
    expect(changed(songs, draft)).toEqual([songs[2]]);
    expect(retag(songs, draft)).toEqual([{ songs: [songs[2].path], set: { year: "2021" } }]);
    expect(changeLabel(songs, draft)).toBe("Change year on 1 song");
    expect(changeLabel(songs, { genre: "Folk" })).toBe("Nothing changed yet");
    expect(changeLabel(songs, { genre: "Pop", year: "1999", artist: "X" })).toBe("Change 3 fields on 3 songs");
    expect(changeLabel(songs, { genre: "Folk", year: "2021" })).toBe("Change year on 1 song");
  });

  it("shows old and new, counted", () => {
    expect(differences(songs, { year: "1999" })).toEqual([
      { field: "year", from: "2021", to: "1999", songs: 2 },
      { field: "year", from: "", to: "1999", songs: 1 },
    ]);
    expect(valuesOf(songs, "album")).toEqual(["Cold Frames", ""]);
  });

  it("takes songs off their album when the album is cleared", () => {
    expect(retag(songs, { album: "" })).toEqual([{ songs: [songs[0].path, songs[1].path], set: { single: true } }]);
    expect(fieldOf(songs[2], "album")).toBe("");
  });

  it("clears numbers and refuses nonsense", () => {
    expect(retag(songs.slice(0, 1), { track: "" })[0].set).toEqual({ track: 0 });
    expect(problemOf({ year: "99" })).toMatch(/four digits/);
    expect(problemOf({ track: "A3" })).toMatch(/number/);
    expect(problemOf({ title: "  " })).toMatch(/empty/);
    expect(problemOf({ year: "", track: "3", artist: "X" })).toBeUndefined();
  });

  it("respells an artist as album artist and as artist", () => {
    const list = [
      song({ title: "a", albumartist: "Björk", artist: "Björk" }),
      song({ title: "b", artist: "Björk" }),
      song({ title: "c" }),
    ];
    expect(respell(list, "Björk", "Bjork")).toEqual([
      { songs: [list[0].path], set: { albumartist: "Bjork" } },
      { songs: [list[0].path, list[1].path], set: { artist: "Bjork" } },
    ]);
  });

  it("numbers songs from 1 on each disc", () => {
    const list = [
      song({ title: "a", track: 1 }),
      song({ title: "b", track: 4 }),
      song({ title: "c", disc: 2, track: 9 }),
    ];
    expect(renumber(list)).toEqual([
      { songs: [list[1].path], set: { track: 2 } },
      { songs: [list[2].path], set: { track: 1 } },
    ]);
  });
});

describe("moving", () => {
  const album = row("One", "Two", "Three", "Four");

  it("puts songs at the end of an album", () => {
    const lone = single("Loose", { genre: undefined, artist: "Quill" });
    const { steps, says } = move([lone], albumOf(album));
    expect(says).toBe("“Loose” becomes track 5 of Cold Frames");
    expect(steps[0].set).toEqual({ album: "Cold Frames", albumartist: "Odile Marrow", year: "2021" });
    expect(steps.at(-1)).toEqual({ songs: [lone.path], set: { genre: "Folk" } });
  });

  it("makes room between two songs", () => {
    const two = [single("A"), single("B")];
    const { steps, says } = move(two, albumOf(album), album[1]);
    expect(says).toBe("2 songs become tracks 2 to 3 of Cold Frames");
    expect(numbered([...album, ...two], steps)).toEqual(["1 One", "2 A", "3 B", "4 Two", "5 Three", "6 Four"]);
  });

  it("fills a gap without pushing the rest", () => {
    const gappy = [album[0], album[2], album[3]];
    const { steps } = move([single("Two again")], albumOf(gappy), album[2]);
    expect(steps.flatMap((step) => step.songs)).not.toContain(album[2].path);
  });

  it("deals the same numbers out again within an album", () => {
    const up = move([album[3]], albumOf(album), album[1]);
    expect(up.says).toBe("“Four” becomes track 2");
    expect(numbered(album, up.steps)).toEqual(["1 One", "2 Four", "3 Two", "4 Three"]);
    const down = move([album[0]], albumOf(album), album[3]);
    expect(numbered(album, down.steps)).toEqual(["1 Two", "2 Three", "3 One", "4 Four"]);
    expect(move([album[1]], albumOf(album), album[2]).steps).toEqual([]);
    expect(move([album[1]], albumOf(album)).steps).toEqual([]);
    expect(move([album[1]], albumOf(album), album[1]).steps).toEqual([]);
  });

  it("follows the disc of the song it lands on", () => {
    const discs = [
      song({ title: "a", disc: 1, track: 1 }),
      song({ title: "b", disc: 2, track: 1 }),
      song({ title: "c", disc: 2, track: 2 }),
    ];
    const { steps, says } = move([single("New")], albumOf(discs), discs[2]);
    expect(says).toBe("“New” becomes track 2 of Cold Frames");
    expect(steps[0].set.disc).toBe(2);
    expect(steps.at(-1)).toEqual({ songs: [discs[2].path], set: { track: 3 } });
    expect(move([discs[0]], albumOf(discs), discs[2]).steps).toEqual([]);
  });

  it("makes singles", () => {
    const shelf = albumOf([single("Loose")]);
    expect(move([album[0]], shelf)).toEqual({
      steps: [{ songs: [album[0].path], set: { single: true } }],
      says: "“One” becomes a single",
    });
    expect(move([single("Other")], shelf).steps).toEqual([]);
  });

  it("follows songs to their new names, also when two trade places", () => {
    expect([
      ...follow(
        ["a", "b", "c"],
        [
          ["a", "b"],
          ["b", "a"],
        ],
      ),
    ]).toEqual(["b", "a", "c"]);
  });
});

it("compares with MusicBrainz, and a missing disc number is disc 1", () => {
  const mine = song({ title: "Slip way", track: 1 });
  expect(disagreements(mine, { ...mine.tags, title: "Slipway", disc: 1, genre: "Pop" })).toEqual(["title"]);
});

it("keeps every song of the mock through a merge", () => {
  const songs = makeLibrary();
  const done = edit(songs, respell(songs, "Harbor Static", "Harbour Static"));
  if (typeof done === "string") throw new Error(done);
  expect(done.songs).toHaveLength(songs.length);
  expect(done.effect.folders).toEqual([
    { from: "Harbor Static/Lanterns EP (2011)", to: "Harbour Static/Lanterns EP (2011)", songs: 3 },
  ]);
  expect(twins(done.songs)).toEqual([]);
});

describe("albums for singles", () => {
  const home = { artist: "Odile Marrow", album: "Glasshouse Weather", year: "2019", disc: 1, track: 2 };
  it("counts the songs of each album, the largest first", () => {
    const songs = [
      single("Low Tide", {}),
      { ...single("Ferry"), home: { ...home, album: "Cold Frames", year: undefined } },
      { ...single("Slow Water"), home },
      { ...single("Salt Road"), home },
    ];
    expect(homes(songs)).toEqual([
      { name: "Odile Marrow: Glasshouse Weather (2019)", songs: 2 },
      { name: "Odile Marrow: Cold Frames", songs: 1 },
    ]);
  });
  it("moves a single to its album", () => {
    const songs = makeLibrary();
    const one = songs.find((each) => each.home) as Song;
    const { songs: after, effect } = moveHome(songs, [one.path]);
    expect(effect.songs).toBe(1);
    expect(after.filter((each) => each.home)).toHaveLength(songs.filter((each) => each.home).length - 1);
    expect(after.find((each) => each.path === effect.paths[0][1])?.tags.album).toBe(one.home?.album);
  });
});

describe("a job in the background", () => {
  const job = { kind: "details" as const, done: 300, total: 300, changed: 300, finished: true };
  it("says what it did", () => {
    expect(jobEnd(job)).toBe("Wrote the details of 300 songs.");
    expect(jobEnd({ ...job, kind: "albums", changed: 1 })).toBe("Moved 1 song to its album.");
  });
  it("says what it left out", () => {
    expect(jobEnd({ ...job, done: 120, changed: 118, failed: 2 })).toBe(
      "Wrote the details of 118 songs. 2 songs didn't work and stayed as before. 180 are left.",
    );
  });
});
