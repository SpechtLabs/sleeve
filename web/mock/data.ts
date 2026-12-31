// Invented music for the mock API. No artist, album or file name here exists.
import type {
  AskedFile,
  AtticEntry,
  Candidate,
  CandidateRow,
  Change,
  Drop,
  Gap,
  Question,
  Rule,
  Track,
} from "../src/lib/types.ts";

const now = Math.floor(Date.now() / 1000);
const ago = (minutes: number) => now - minutes * 60;

let nextFile = 100;
function file(path: string, duration: number, extra: Partial<AskedFile> = {}): AskedFile {
  nextFile += 1;
  const title = path
    .replace(/^.*\//, "")
    .replace(/\.[a-z0-9]+$/, "")
    .replace(/^\d+[ .-]+/, "");
  return {
    id: nextFile,
    path,
    codec: path.endsWith(".flac") ? "flac" : path.endsWith(".opus") ? "opus" : "mp3",
    tags: { title },
    guess: { artist: "", title },
    duration,
    bitrate: path.endsWith(".flac") ? 912 : 320,
    bits: path.endsWith(".flac") ? 16 : undefined,
    rate: 44100,
    ...extra,
  };
}

const saltTitles = [
  "Salt Year",
  "Tin Roof Hymn",
  "Causeway",
  "A Map of the Reservoir",
  "Half Light",
  "Brine",
  "Quarry Song",
  "The Long Field",
  "Ninety Days",
  "Understorey",
  "Pilot Whale",
  "Closing the Gate",
  "Causeway (demo)",
];
const saltLengths = [238, 252, 211, 302, 167, 280, 195, 381, 224, 245, 232, 336, 200];
const saltFiles = saltTitles.map((title, index) =>
  file(`Vesper Lanes - Salt Year/${String(index + 1).padStart(2, "0")} ${title}.flac`, saltLengths[index], {
    tags: { title, artist: "Vesper Lanes", album: "Salt Year", track: index + 1 },
  }),
);

function rows(extraTracks: [string, number][], through: number, longer: Record<number, number> = {}): CandidateRow[] {
  const placed: CandidateRow[] = saltFiles.slice(0, through).map((item, index) => ({
    title: saltTitles[index],
    file: item.path,
    seconds: saltLengths[index] + (longer[index + 1] ?? 0),
    off: -(longer[index + 1] ?? 0),
    track: index + 1,
    disc: 1,
    ok: !longer[index + 1],
    acoustic: true,
    names: true,
  }));
  const left: CandidateRow[] = saltFiles
    .slice(through)
    .map((item) => ({ file: item.path, seconds: 0, off: 0, ok: false, acoustic: false, names: false }));
  const missing: CandidateRow[] = extraTracks.map(([title, seconds], index) => ({
    title,
    seconds,
    off: 0,
    track: through + index + 1,
    disc: 1,
    ok: false,
    acoustic: false,
    names: false,
  }));
  return [...placed, ...left, ...missing];
}

const editions: Candidate[] = [
  {
    release: "11111111-aaaa-4aaa-8aaa-000000000001",
    title: "Salt Year",
    artist: "Vesper Lanes",
    date: "2009-03-02",
    country: "GB",
    format: "CD",
    rows: rows([], 12),
    ok: 12,
    tracks: 12,
    layout: false,
  },
  {
    release: "11111111-aaaa-4aaa-8aaa-000000000002",
    title: "Salt Year",
    disambiguation: "Japan edition",
    artist: "Vesper Lanes",
    date: "2009-05-20",
    country: "JP",
    format: "CD",
    rows: rows([["Winter Kitchen", 267]], 13),
    ok: 13,
    tracks: 14,
    layout: false,
  },
  {
    release: "11111111-aaaa-4aaa-8aaa-000000000003",
    title: "Salt Year",
    disambiguation: "10th anniversary",
    artist: "Vesper Lanes",
    date: "2019-03-01",
    country: "XE",
    format: "2×CD",
    rows: rows(
      [
        ["Winter Kitchen", 267],
        ["Brine (live)", 301],
        ["Half Light (live)", 180],
        ["Quarry Song (live)", 214],
        ["Salt Year (live)", 250],
      ],
      13,
      { 8: 27, 10: 6, 12: 13 },
    ),
    ok: 10,
    tracks: 18,
    layout: false,
  },
];

const cover = (title: string, pattern: string) => `Harbour Static - ${title} ${pattern}.opus`;
const wren = "(Wren Okafor vocal cover)";

function single(
  id: number,
  drop: number,
  path: string,
  duration: number,
  why: Question["why"],
  suggestion: Question["body"]["suggestion"],
  more: Partial<Question["body"]> = {},
  tags: AskedFile["tags"] = {},
): Question {
  return {
    id,
    drop,
    why,
    title: path.replace(/^.*\//, "").replace(/\.[a-z0-9]+$/, ""),
    state: "open",
    created: ago(90 - id),
    body: { files: [file(path, duration, { tags, guess: suggestion })], candidates: [], suggestion, ...more },
  };
}

export function questions(): Question[] {
  const list: Question[] = [
    {
      id: 1,
      drop: 3,
      why: "uncertain",
      title: "Vesper Lanes - Salt Year",
      state: "open",
      created: ago(40),
      body: {
        files: saltFiles,
        candidates: editions,
        suggestion: { artist: "Vesper Lanes", title: "", album: "Salt Year", year: "2009" },
      },
    },
    single(
      2,
      4,
      cover("Lanterns", wren),
      221,
      "no-reliable",
      { artist: "Wren Okafor", title: "Lanterns", pattern: wren },
      {
        hits: [
          {
            id: "22222222-bbbb-4bbb-8bbb-000000000001",
            title: "Lanterns",
            artists: ["Harbour Static"],
            score: 0.71,
            duration: 235,
          },
        ],
      },
      { artist: "Harbour Static", title: `Lanterns ${wren}` },
    ),
    single(
      3,
      2,
      "06 Track 6 (1).mp3",
      204,
      "no-reliable",
      { artist: "Harbour Static", title: "Slipway" },
      {},
      { title: "Track 6" },
    ),
    single(
      4,
      2,
      "f_00412.mp3",
      187,
      "unknown",
      { artist: "Tolliver Finch", title: "Ash Wednesday Radio" },
      {},
      { artist: "Tolliver Finch", title: "Ash Wednesday Radio" },
    ),
    single(
      5,
      2,
      "f_00413.mp3",
      243,
      "unknown",
      { artist: "Tolliver Finch", title: "Borrowed Coat" },
      {},
      { artist: "Tolliver Finch", title: "Borrowed Coat" },
    ),
    single(
      6,
      2,
      "Odile Marrow - Greenhouse (live).mp3",
      312,
      "no-candidate",
      { artist: "Odile Marrow", title: "Greenhouse (live)" },
      {},
      { artist: "Odile Marrow", title: "Greenhouse (live)" },
    ),
    single(
      7,
      2,
      cover("Night Ferry", wren),
      198,
      "unknown",
      { artist: "Wren Okafor", title: "Night Ferry", pattern: wren },
      {},
      { artist: "Harbour Static" },
    ),
    single(8, 2, "f_00520.mp3", 178, "unknown", { artist: "", title: "" }),
    {
      id: 20,
      drop: 2,
      why: "no-candidate",
      title: "Night Ferry to Nowhere",
      state: "open",
      created: ago(44),
      body: {
        files: Array.from({ length: 9 }, (_, index) =>
          file(`Night Ferry to Nowhere/Track ${String(index + 1).padStart(2, "0")}.mp3`, 610 + index * 47, {
            tags: { title: `Track ${String(index + 1).padStart(2, "0")}`, track: index + 1 },
          }),
        ),
        candidates: [],
        suggestion: { artist: "", title: "", album: "Night Ferry to Nowhere" },
        book: "About 52% of it sounds like talking",
      },
    },
    {
      id: 9,
      drop: 3,
      why: "replace",
      title: "Kiln & Tide - Understudy",
      state: "open",
      created: ago(38),
      body: {
        files: [
          "Prompt Corner",
          "Understudy",
          "Fly Loft",
          "Iron Curtain",
          "House Lights",
          "Ghost Light",
          "Cue to Cue",
          "Strike",
          "Dark Night",
          "Curtain Call",
        ].map((title, index) =>
          file(`Kiln & Tide - Understudy/${String(index + 1).padStart(2, "0")} ${title}.flac`, 190 + index * 13, {
            flags: ["lowpass"],
            tags: { title, artist: "Kiln & Tide", album: "Understudy", track: index + 1 },
          }),
        ),
        candidates: [],
        suggestion: { artist: "Kiln & Tide", title: "", album: "Understudy", year: "2011" },
        existing: {
          dir: "Kiln & Tide/Understudy (2011)",
          tracks: Array.from({ length: 10 }, (_, index) => ({
            title: `Track ${index + 1}`,
            codec: "mp3",
            disc: 1,
            track: index + 1,
            bitrate: 320,
            rate: 44100,
            duration: 190 + index * 13,
          })),
        },
      },
    },
    single(
      10,
      3,
      "Night Ferry Timetable/13 Harbour Lights (radio session).flac",
      256,
      "odd-track",
      { artist: "Harbour Static", title: "Harbour Lights (radio session)" },
      {
        existing: {
          dir: "Harbour Static/Night Ferry Timetable (2014)",
          tracks: Array.from({ length: 12 }, (_, index) => ({
            title: `Track ${index + 1}`,
            codec: "flac",
            disc: 1,
            track: index + 1,
            bitrate: 900,
            bits: 16,
            rate: 44100,
            duration: 200,
          })),
        },
      },
      { artist: "Harbour Static", title: "Harbour Lights (radio session)", album: "Night Ferry Timetable" },
    ),
    {
      id: 11,
      drop: 2,
      why: "no-candidate",
      title: "Various Artists - Nordlicht Sampler 2005",
      state: "open",
      created: ago(30),
      body: {
        files: ["Glass Harbour", "Polar Day", "Driftwood Radio", "Skerry", "Midsummer Static", "Lighthouse Keeper"].map(
          (title, index) =>
            file(`${String(index + 1).padStart(2, "0")} ${title}.mp3`, 180 + index * 21, {
              tags: { title, album: "Nordlicht Sampler 2005", track: index + 1 },
            }),
        ),
        candidates: [],
        suggestion: { artist: "Various Artists", title: "", album: "Nordlicht Sampler 2005", year: "2005" },
      },
    },
    {
      ...single(
        12,
        2,
        "Tolliver Finch - Borrowed Coat (acoustic).mp3",
        201,
        "damaged",
        { artist: "Tolliver Finch", title: "Borrowed Coat (acoustic)" },
        {},
        { artist: "Tolliver Finch", title: "Borrowed Coat (acoustic)" },
      ),
    },
    single(
      13,
      2,
      "The Paper Meridians - Vacancy.mp3",
      223,
      "failed",
      { artist: "The Paper Meridians", title: "Vacancy" },
      {},
      { artist: "The Paper Meridians", title: "Vacancy" },
    ),
  ];
  for (const question of list) {
    const first = question.body.files?.[0];
    if (first && question.why === "damaged")
      first.error = "The file has a hole of about 2 MB at 1:12. Everything before and after it plays.";
    if (first && question.why === "failed")
      first.error = "The file's tag block is locked: sleeve could read it but not write it. The audio is fine.";
  }
  return list;
}

export function drops(): Drop[] {
  return [
    {
      id: 7,
      name: "untitled (3).mp3",
      origin: "browser",
      state: "done",
      bytes: 9_100_000,
      others: {},
      created: ago(4),
      finished: ago(3),
      count: { known: 1 },
      files: 1,
      found: [
        {
          state: "known",
          artist: "The Paper Meridians",
          title: "Ice Machine",
          album: "Low Sun Motel",
          year: "2006",
          dir: "The Paper Meridians/Low Sun Motel (2006)",
          path: "The Paper Meridians/Low Sun Motel (2006)/03 - Ice Machine.flac",
          files: 1,
          file: { codec: "flac", bits: 16, rate: 44100, bitrate: 900, duration: 227 },
        },
      ],
    },
    {
      id: 5,
      name: "Glasshouse Weather",
      origin: "browser",
      state: "failed",
      message: "The tagged copy didn't match the original, so sleeve stopped.",
      bytes: 388_000_000,
      others: { ".jpg": 1 },
      created: ago(12),
      finished: 0,
      count: { new: 14 },
      files: 14,
    },
    {
      id: 3,
      name: "CD rips, March",
      origin: "watched folder",
      state: "working",
      bytes: 1_240_000_000,
      others: { ".log": 3, ".cue": 3, ".jpg": 3 },
      created: ago(41),
      finished: 0,
      count: { shelved: 12, asked: 24, new: 12 },
      files: 48,
      step: { kind: "step", drop: 3, step: "shelve", message: "Verifying Night Ferry Timetable", done: 5, total: 12 },
    },
    {
      id: 2,
      name: "Recovered pile",
      origin: "browser",
      state: "working",
      bytes: 1_702_000_000,
      others: { ".jpg": 4, ".txt": 1, ".ini": 1 },
      created: ago(118),
      finished: 0,
      count: { shelved: 121, asked: 15, attic: 29, known: 17, new: 32 },
      files: 214,
      found: [
        {
          state: "shelved",
          artist: "Harbour Static",
          title: "Night Ferry Timetable",
          year: "2014",
          dir: "Harbour Static/Night Ferry Timetable (2014)",
          files: 11,
        },
        {
          state: "attic",
          artist: "Tolliver Finch",
          title: "Signal Fires",
          year: "2003",
          dir: "Tolliver Finch/Signal Fires (2003)",
          files: 5,
        },
      ],
      foundMore: 38,
      step: {
        kind: "step",
        drop: 2,
        step: "identify",
        message: "Asking MusicBrainz about 32 files",
        done: 11,
        total: 32,
      },
    },
    {
      id: 6,
      name: "Tide Tables EP",
      origin: "browser",
      state: "waiting",
      message:
        "MusicBrainz is overloaded or can't be reached. sleeve tries again by itself, less often the longer it takes; other drops go on.",
      bytes: 96_000_000,
      others: {},
      created: ago(8),
      finished: 0,
      count: { new: 5 },
      files: 5,
    },
    {
      id: 4,
      name: `${cover("Lanterns", wren)}`,
      origin: "browser",
      state: "done",
      bytes: 4_100_000,
      others: {},
      created: ago(133),
      finished: ago(132),
      count: { asked: 1 },
      files: 1,
      found: [{ state: "asked", title: cover("Lanterns", wren).replace(".opus", ""), files: 1, question: 4 }],
    },
    {
      id: 1,
      name: "Low Sun Motel",
      origin: "browser",
      state: "done",
      bytes: 312_000_000,
      others: { ".jpg": 1 },
      created: ago(225),
      finished: ago(219),
      count: { shelved: 11 },
      files: 11,
      found: [
        {
          state: "shelved",
          artist: "The Paper Meridians",
          title: "Low Sun Motel",
          year: "2006",
          dir: "The Paper Meridians/Low Sun Motel (2006)",
          files: 11,
        },
      ],
    },
  ];
}

function track(dir: string, artist: string, album: string, number: number, title: string, codec = "flac"): Track {
  return {
    path: `${dir}/${String(number).padStart(2, "0")} - ${title}.${codec}`,
    dir,
    album: true,
    tags: { title, artist, albumartist: artist, album, track: number, disc: 1 },
    file: {
      codec,
      bits: codec === "flac" ? 16 : undefined,
      rate: 44100,
      bitrate: codec === "flac" ? 900 : 192,
      duration: 210,
      size: codec === "flac" ? 28_400_000 : 7_100_000,
    },
  };
}

const atticEntry = (
  path: string,
  title: string,
  why: string,
  sizeOf: number,
  minutes: number,
  was = "",
): AtticEntry => ({ path, was, why, title, drop: 1, size: sizeOf, created: ago(minutes) });

export function changes(): Change[] {
  const lowSun = "The Paper Meridians/Low Sun Motel (2006)";
  const lowSunTitles = [
    "Vacancy",
    "Low Sun Motel",
    "Ice Machine",
    "Route Nine",
    "Room Key",
    "Pool Closed",
    "Night Clerk",
    "Checkout",
    "Neon Hum",
    "Gideon",
    "Last Exit",
  ];
  return [
    {
      id: 9,
      kind: "filled",
      title: "Tolliver Finch - Signal Fires",
      dir: "Tolliver Finch/Signal Fires (2003)",
      evidence: [
        "Fingerprint and length agree with tracks 2, 4, 7 and 9 of an album you have.",
        "Checked: all 4 files decode without faults.",
        "Verified: after tagging, the audio is identical to what you dropped.",
      ],
      added: [2, 4, 7, 9].map((number) =>
        track("Tolliver Finch/Signal Fires (2003)", "Tolliver Finch", "Signal Fires", number, `Song ${number}`, "mp3"),
      ),
      drop: 2,
      created: ago(64),
      undone: 0,
    },
    {
      id: 8,
      kind: "added",
      title: "Harbour Static - Night Ferry Timetable",
      dir: "Harbour Static/Night Ferry Timetable (2014)",
      evidence: [
        "Rebuilt from the pile by fingerprint: 11 of 12 tracks fit one release.",
        "Checked: all 11 files decode without faults.",
        "Verified: after tagging, the audio is identical to what you dropped.",
      ],
      added: Array.from({ length: 11 }, (_, index) =>
        track(
          "Harbour Static/Night Ferry Timetable (2014)",
          "Harbour Static",
          "Night Ferry Timetable",
          index + 1,
          `Crossing ${index + 1}`,
          "mp3",
        ),
      ),
      drop: 2,
      created: ago(71),
      undone: 0,
    },
    {
      id: 7,
      kind: "aside",
      title: "Recovered pile",
      dir: "",
      evidence: ["The library already has this in the same or better quality"],
      attic: Array.from({ length: 29 }, (_, index) =>
        atticEntry(
          `drop-2/Slipway (${index + 1}).mp3`,
          `Harbour Static - Slipway (${index + 1})`,
          "duplicate",
          8_300_000,
          80,
        ),
      ),
      drop: 2,
      created: ago(80),
      undone: 0,
    },
    {
      id: 6,
      kind: "undo",
      title: "Odile Marrow - Tidewrack",
      dir: "",
      evidence: ["Taken back by you"],
      drop: 2,
      undoes: 5,
      created: ago(95),
      undone: 0,
    },
    {
      id: 5,
      kind: "added",
      title: "Odile Marrow - Tidewrack",
      dir: "Odile Marrow/Singles",
      evidence: ["Fingerprint, artist, title and length agree on one recording."],
      added: [track("Odile Marrow/Singles", "Odile Marrow", "Singles", 0, "Tidewrack", "mp3")],
      drop: 2,
      created: ago(101),
      undone: ago(95),
    },
    {
      id: 4,
      kind: "replaced",
      title: "The Paper Meridians - Low Sun Motel",
      dir: lowSun,
      evidence: [
        "Identified by disc layout: the 11 track lengths match a MusicBrainz disc to the exact sector, and the titles agree.",
        "Checked: all 11 files decode without faults.",
        "Verified: after tagging, the audio is identical to what you dropped, sample for sample.",
        "Replaced a worse copy: your MP3 version (192 kbit/s, 11 tracks) moved to the attic.",
      ],
      added: lowSunTitles.map((title, index) =>
        track(lowSun, "The Paper Meridians", "Low Sun Motel", index + 1, title),
      ),
      removed: lowSunTitles.map((title, index) =>
        track(lowSun, "The Paper Meridians", "Low Sun Motel", index + 1, title, "mp3"),
      ),
      attic: [
        atticEntry(
          "replaced/Low Sun Motel (2006)",
          "The Paper Meridians - Low Sun Motel",
          "replaced",
          78_000_000,
          219,
          lowSun,
        ),
      ],
      drop: 1,
      created: ago(219),
      undone: 0,
    },
    {
      id: 3,
      kind: "added",
      title: "Odile Marrow - Glasshouse Weather",
      dir: "Odile Marrow/Glasshouse Weather (2019)",
      evidence: [
        "You chose the edition.",
        "Checked: all 14 files decode without faults.",
        "Verified: after tagging, the audio is identical to what you dropped.",
      ],
      added: Array.from({ length: 14 }, (_, index) =>
        track(
          "Odile Marrow/Glasshouse Weather (2019)",
          "Odile Marrow",
          "Glasshouse Weather",
          index + 1,
          `Pane ${index + 1}`,
        ),
      ),
      drop: 0,
      created: ago(60 * 26),
      undone: 0,
      shared: { waiting: 0, sent: 3, sentAt: ago(12) },
    },
  ];
}

export function attic(): AtticEntry[] {
  return [
    atticEntry(
      "replaced/Low Sun Motel (2006)",
      "The Paper Meridians - Low Sun Motel",
      "replaced",
      78_000_000,
      219,
      "The Paper Meridians/Low Sun Motel (2006)",
    ),
    ...Array.from({ length: 5 }, (_, index) =>
      atticEntry(
        `drop-2/Slipway (${index + 1}).mp3`,
        "Harbour Static - Slipway",
        "duplicate",
        8_300_000,
        80,
        `Slipway (${index + 1}).mp3`,
      ),
    ),
    atticEntry(
      "drop-2/Borrowed Coat (acoustic).mp3",
      "Tolliver Finch - Borrowed Coat (acoustic)",
      "discarded",
      6_000_000,
      75,
      "Tolliver Finch - Borrowed Coat (acoustic).mp3",
    ),
    atticEntry(
      "discarded/Understudy flac",
      "Kiln & Tide - Understudy",
      "worse",
      287_000_000,
      60 * 30,
      "Kiln & Tide - Understudy",
    ),
    atticEntry("discarded/f_00231.mp3", "f_00231", "discarded", 4_000_000, 60 * 50, "f_00231.mp3"),
  ];
}

export function gaps(): Gap[] {
  const marks = (total: number, missing: number[]) =>
    Array.from({ length: total }, (_, index) => !missing.includes(index + 1));
  return [
    {
      dir: "Tolliver Finch/Signal Fires (2003)",
      artist: "Tolliver Finch",
      album: "Signal Fires",
      release: "g1",
      year: "2003",
      marks: marks(12, [5, 11]),
      missing: ["5. Kerosene Hymnal", "11. Last Bus to Marlow"],
      silent: [],
      hidden: false,
    },
    {
      dir: "Harbour Static/Night Ferry Timetable (2014)",
      artist: "Harbour Static",
      album: "Night Ferry Timetable",
      release: "g2",
      year: "2014",
      marks: marks(12, [6]),
      missing: ["6. Slipway"],
      silent: [],
      hidden: false,
    },
    {
      dir: "Marrow & Vane/The Quiet Engine (1998)",
      artist: "Marrow & Vane",
      album: "The Quiet Engine",
      release: "g3",
      year: "1998",
      marks: marks(14, [1, 2, 3, 4, 6, 7, 8, 9, 10, 11, 12, 13, 14]),
      missing: [
        "1. Flywheel",
        "2. Governor",
        "3. Idle",
        "4. Choke",
        "6. Tappet",
        "7. Sump",
        "8. Manifold",
        "9. Crankcase",
        "10. Dipstick",
        "11. Gasket",
        "12. Camshaft",
        "13. Bore",
        "14. Stroke",
      ],
      silent: [],
      hidden: false,
    },
    {
      dir: "Odile Marrow/Glasshouse Weather (2019)",
      artist: "Odile Marrow",
      album: "Glasshouse Weather",
      release: "g4",
      year: "2019",
      marks: marks(14, []),
      missing: [],
      silent: ["disc 2, DVD-Video, 8 tracks"],
      hidden: false,
    },
    {
      dir: "Kiln & Tide/Bootleg Matinee (2008)",
      artist: "Kiln & Tide",
      album: "Bootleg Matinee",
      release: "g5",
      year: "2008",
      marks: marks(9, [9]),
      missing: ["9. Encore (hidden track)"],
      silent: [],
      hidden: true,
    },
  ];
}

export function rules(): Rule[] {
  return [{ id: 1, pattern: wren, artist: "Wren Okafor", uses: 11, created: ago(60 * 24 * 3) }];
}

export { editions };
