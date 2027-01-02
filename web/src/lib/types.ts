// The API as docs/reference/api.md describes it. The JSON tags of the Go types are
// the truth; when one changes, change it here.

export type DropState = "receiving" | "waiting" | "working" | "done" | "failed" | "canceled";
export type FileState = "shelved" | "asked" | "attic" | "known" | "undone" | "new" | "book";
export type StepName = "receive" | "check" | "identify" | "shelve";

export interface LiveEvent {
  kind: "drop" | "step" | "inbox" | "library" | "gaps" | "edit" | "details" | "job";
  drop?: number;
  state?: string;
  step?: StepName;
  message?: string;
  done: number;
  total: number;
}

/** What files of a drop turned out to be: one song, or several songs of an album. */
export interface Found {
  state: "shelved" | "known" | "attic" | "asked";
  artist?: string;
  /** Of the song, or of the album if there are several files. */
  title: string;
  /** Only for a single song that lives in an album folder. */
  album?: string;
  year?: string;
  dir?: string;
  path?: string;
  files: number;
  question?: number;
  file?: { codec: string; bits?: number; rate: number; bitrate: number; duration: number };
}

export interface Drop {
  id: number;
  name: string;
  origin: string;
  state: DropState;
  message?: string;
  bytes: number;
  others: Record<string, number> | null;
  created: number;
  finished: number;
  count: Partial<Record<FileState, number>> | null;
  files: number;
  found?: Found[] | null;
  /** Songs and albums beyond the ones in `found`. */
  foundMore?: number;
  step?: LiveEvent;
}

export interface TagSet {
  title: string;
  artist: string;
  albumartist: string;
  album: string;
  year?: string;
  originaldate?: string;
  track?: number;
  disc?: number;
}

/** Every tag that a song in the library has. */
export interface SongTags extends TagSet {
  genre?: string;
  bpm?: number;
  moods?: string[];
  tracktotal?: number;
  disctotal?: number;
  recording?: string;
  release?: string;
}

/** What a song's file lacks and sleeve found out. */
export interface Details {
  genre?: string;
  bpm?: number;
  moods?: string[];
}

/** Work on many songs that goes on without the page. */
export interface Job {
  kind: "details" | "albums" | "artists";
  done: number;
  total: number;
  changed: number;
  failed?: number;
  problem?: string;
  waiting?: boolean;
  stopping?: boolean;
  finished?: boolean;
}

/** The album that a single belongs to. */
export interface Home {
  artist: string;
  album: string;
  year?: string;
  disc: number;
  track: number;
}

/** A song of the library. Its path is its name. */
export interface Song {
  path: string;
  dir: string;
  tags: SongTags;
  found?: Details;
  home?: Home;
  codec: string;
  size: number;
  duration: number;
  rate: number;
  bits?: number;
  bitrate: number;
  damaged?: boolean;
  /** Missing while sleeve hasn't looked. */
  cover?: boolean;
}

/** The tags to write. What isn't named stays as it is. */
export interface Fields {
  title?: string;
  artist?: string;
  albumartist?: string;
  album?: string;
  year?: string;
  genre?: string;
  track?: number;
  disc?: number;
  /** Takes the songs off their album. */
  single?: boolean;
}

export interface Retag {
  songs: string[];
  set: Fields;
}

/** What an edit does, or would do. */
export interface Effect {
  songs: number;
  folders: { from: string; to: string; songs: number }[];
  /** Old and new path of every song that gets another one. */
  paths: [string, string][];
  notes: string[];
  change?: number;
}

/** Songs next to what a MusicBrainz link says about them. */
export interface Linked {
  id: string;
  kind: "release" | "recording";
  title: string;
  artist: string;
  year: string;
  songs: { path: string; tags?: SongTags; off: number; fits: boolean }[];
  missing: string[];
}

export interface Track {
  path: string;
  dir: string;
  album: boolean;
  tags: TagSet;
  file: { codec: string; bits?: number; rate: number; bitrate: number; duration: number; size: number };
}

export interface AtticEntry {
  path: string;
  was: string;
  why: string;
  title: string;
  drop: number;
  size: number;
  created: number;
}

export type ChangeKind = "added" | "replaced" | "filled" | "aside" | "restored" | "undo" | "edited" | "ids" | "book";

export interface Change {
  id: number;
  kind: ChangeKind;
  title: string;
  dir: string;
  evidence?: string[] | null;
  added?: Track[] | null;
  removed?: Track[] | null;
  attic?: AtticEntry[] | null;
  emptied?: AtticEntry[] | null;
  drop: number;
  undoes?: number;
  created: number;
  undone: number;
  /** How many songs got other tags or another cover. */
  edited?: number;
  /** How many files went to the audiobooks. */
  books?: number;
  /** Matches of this change that go to AcoustID, or went there. */
  shared?: Shared;
}

export interface Shared {
  waiting: number;
  sent: number;
  /** When the first one goes. */
  due?: number;
  /** When the last one went. */
  sentAt?: number;
}

export interface State {
  drops: Drop[] | null;
  last?: Change;
  version: string;
  watched: string;
  /** Who signed in, if sleeve has a sign-in of its own. */
  user?: string;
  inbox: number;
  songs: number;
  atticFiles: number;
  atticBytes: number;
  gaps: number;
  /** Matches made by hand go to AcoustID. */
  shares?: boolean;
  /** Audiobooks have a folder of their own. */
  books?: boolean;
  /** How far sleeve is with looking up genre, tempo and mood. Missing if it doesn't. */
  lookup?: { done: number; total: number };
  /** Singles that sleeve has looked for an album for. */
  searched?: { done: number; total: number };
  job?: Job;
}

export interface Suggestion {
  artist: string;
  title: string;
  album?: string;
  year?: string;
  pattern?: string;
}

export interface FileTags {
  title?: string;
  artist?: string;
  albumArtist?: string;
  album?: string;
  date?: string;
  track?: number;
  disc?: number;
}

export interface AskedFile {
  id: number;
  path: string;
  codec: string;
  error?: string;
  flags?: string[] | null;
  tags: FileTags;
  guess: Suggestion;
  duration: number;
  bitrate: number;
  bits?: number;
  rate: number;
}

export interface CandidateRow {
  title?: string;
  file?: string;
  seconds: number;
  off: number;
  disc?: number;
  track?: number;
  ok: boolean;
  acoustic: boolean;
  names: boolean;
}

export interface Candidate {
  release: string;
  title: string;
  artist: string;
  date: string;
  country: string;
  format: string;
  disambiguation?: string;
  rows: CandidateRow[] | null;
  ok: number;
  tracks: number;
  layout: boolean;
}

export interface KnownSong {
  title: string;
  codec: string;
  disc: number;
  track: number;
  bitrate: number;
  bits?: number;
  rate: number;
  duration: number;
}

export interface Hit {
  id: string;
  title: string;
  artists: string[] | null;
  score: number;
  duration: number;
}

export type Why =
  | "uncertain"
  | "no-candidate"
  | "unknown"
  | "no-reliable"
  | "clip"
  | "odd-track"
  | "second-file"
  | "damaged"
  | "replace"
  | "failed"
  | "restored";

export interface Question {
  id: number;
  drop: number;
  why: Why;
  title: string;
  state: string;
  created: number;
  body: {
    files: AskedFile[] | null;
    candidates: Candidate[] | null;
    suggestion: Suggestion;
    existing?: { dir: string; tracks: KnownSong[] | null };
    hits?: Hit[] | null;
    /** Why this may be an audiobook. */
    book?: string;
  };
}

export interface Answer {
  action: "release" | "recording" | "tags" | "bonus" | "book" | "replace" | "keep-both" | "discard";
  release?: string;
  recording?: string;
  artist?: string;
  title?: string;
  album?: string;
  year?: string;
  pattern?: string;
  files?: number[];
}

export interface Compared {
  release?: Candidate;
  recording?: { id: string; title: string; artist: string; goes: string; off: number };
}

export interface Rule {
  id: number;
  pattern: string;
  artist: string;
  uses: number;
  created: number;
}

export interface Gap {
  dir: string;
  artist: string;
  album: string;
  release: string;
  year: string;
  marks: boolean[] | null;
  missing: string[] | null;
  silent: string[] | null;
  hidden: boolean;
}

export interface Gaps {
  ready: boolean;
  /** Albums whose track list sleeve couldn't get. */
  unchecked?: number;
  albums: Gap[] | null;
}
