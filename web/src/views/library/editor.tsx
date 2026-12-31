"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { PlayButton } from "@/components/parts";
import { send } from "@/lib/client";
import { duration, plural, quality, size } from "@/lib/format";
import {
  type Album,
  changed,
  changeLabel,
  type Draft,
  detailsOf,
  differences,
  type Field,
  faultNames,
  fieldNames,
  problemOf,
  renumber,
  retag,
  valuesOf,
} from "@/lib/library";
import type { Effect, Retag, Song } from "@/lib/types";
import { cn } from "@/lib/utils";
import { Art } from "./shelf";

const lists: Partial<Record<Field, string>> = {
  artist: "lib-artists",
  albumartist: "lib-artists",
  album: "lib-albums",
  genre: "lib-genres",
};

/** What the server says an edit would do to files and folders. Asked a moment after the last key. */
function useEffectOf(steps: Retag[] | undefined): { effect?: Effect; problem?: string } {
  const body = steps ? JSON.stringify({ steps, try: true }) : undefined;
  const [answer, setAnswer] = useState<{ body: string; effect?: Effect; problem?: string }>();
  useEffect(() => {
    if (!body) return;
    let gone = false;
    const timer = setTimeout(() => {
      send<Effect>("POST", "/api/library/edit", JSON.parse(body)).then(
        (effect) => !gone && setAnswer({ body, effect }),
        (cause: Error) => !gone && setAnswer({ body, problem: cause.message }),
      );
    }, 250);
    return () => {
      gone = true;
      clearTimeout(timer);
    };
  }, [body]);
  return answer && answer.body === body ? answer : {};
}

function FieldRow({
  field,
  songs,
  draft,
  onDraft,
  onApply,
}: {
  field: Field;
  songs: Song[];
  draft: Draft;
  onDraft: (draft: Draft) => void;
  onApply: () => void;
}) {
  const values = valuesOf(songs, field);
  const mixed = values.length > 1;
  const typed = draft[field];
  const touched = typed !== undefined;
  const set = (value: string | undefined) => {
    const next = { ...draft };
    if (value === undefined || (!mixed && value === values[0])) delete next[field];
    else next[field] = value;
    onDraft(next);
  };
  const single = field === "album" && values.includes("");
  const canClear = (field === "year" || field === "genre" || field === "album") && values.some(Boolean);
  const id = `lib-${field}`;
  return (
    <div className={cn("edit-field", touched && "touched")}>
      <label htmlFor={id}>{fieldNames[field]}</label>
      <input
        id={id}
        className="field"
        value={typed ?? (mixed ? "" : values[0])}
        placeholder={mixed ? `${values.length} different, kept` : single ? "none, it's a single" : "empty"}
        list={lists[field]}
        inputMode={field === "year" || field === "track" || field === "disc" ? "numeric" : undefined}
        autoComplete="off"
        data-1p-ignore=""
        onChange={(event) => set(event.target.value)}
        onKeyDown={(event) => {
          if (event.key === "Enter") {
            event.preventDefault();
            onApply();
          } else if (event.key === "Escape") {
            event.stopPropagation();
            if (touched) set(undefined);
            else event.currentTarget.blur();
          }
        }}
      />
      {touched ? (
        <button type="button" className="link t-small" onClick={() => set(undefined)}>
          Keep
        </button>
      ) : canClear && field !== "album" ? (
        <button type="button" className="link t-small quiet" onClick={() => set("")}>
          Clear
        </button>
      ) : (
        <span />
      )}
      {(mixed || (field === "album" && canClear && !touched)) && (
        <div className="edit-values">
          {(mixed ? values.slice(0, 3) : []).map((value) => (
            <button key={value} type="button" className="link" onClick={() => set(value)}>
              {value || (field === "album" ? "no album" : "empty")}
            </button>
          ))}
          {values.length > 3 && <span className="quiet">and {values.length - 3} more</span>}
          {field === "album" && !values.includes("") && (
            <button type="button" className="link quiet" onClick={() => set("")}>
              {songs.length === 1 ? "Make it a single" : "Make them singles"}
            </button>
          )}
        </div>
      )}
    </div>
  );
}

function Preview({ songs, draft, steps }: { songs: Song[]; draft: Draft; steps?: Retag[] }) {
  const { effect, problem } = useEffectOf(steps);
  const rows = differences(songs, draft);
  if (!rows.length) return null;
  const nothing = (field: Field) => (field === "album" ? "no album" : "empty");
  return (
    <div className="edit-diff" aria-live="polite">
      {rows.slice(0, 6).map(({ field, from, to, songs: count }) => (
        <p key={`${field}-${from}`}>
          {fieldNames[field]}: <s>{from || nothing(field)}</s> → <b>{to || nothing(field)}</b>
          {songs.length > 1 && <span className="quiet"> on {plural(count, "song")}</span>}
        </p>
      ))}
      {rows.length > 6 && <p className="quiet">and {rows.length - 6} more values</p>}
      {effect?.folders.slice(0, 3).map(({ from, to }) => (
        <p key={`${from}-${to}`} className="t-small quiet">
          Folder: <s>{from}</s> → {to}
        </p>
      ))}
      {(effect?.folders.length ?? 0) > 3 && (
        <p className="t-small quiet">and {(effect?.folders.length ?? 0) - 3} more folders</p>
      )}
      {effect && effect.songs > changed(songs, draft).length && (
        <p className="t-small">
          The rest of the album gets new file names, too: {plural(effect.songs, "song")} in all, because the discs are
          counted in them.
        </p>
      )}
      {effect?.notes.map((note) => (
        <p key={note} className="ask">
          {note}
        </p>
      ))}
      {problem && (
        <p className="text-bad" role="alert">
          {problem}
        </p>
      )}
    </div>
  );
}

export interface EditorProps {
  songs: Song[];
  albums: Album[];
  /** Selected songs that the search or a filter hides right now. */
  hidden: number;
  draft: Draft;
  busy: boolean;
  onDraft: (draft: Draft) => void;
  onEdit: (steps: Retag[], said: string) => void;
  onCover: (songs: Song[], picture?: string) => void;
  onMove: () => void;
  onPickUp: () => void;
  onLink: () => void;
  onNothing: () => void;
  /** What sleeve found out about the songs. */
  found?: React.ReactNode;
}

/** Reads a picture for the server. A drop on the page would be music. */
function readPicture(file: File): Promise<string> {
  return new Promise((done, failed) => {
    const reader = new FileReader();
    reader.onload = () => done(String(reader.result).replace(/^[^,]*,/, ""));
    reader.onerror = () => failed(new Error("The browser can't read this picture."));
    reader.readAsDataURL(file);
  });
}

export function Editor(props: EditorProps) {
  const { songs, albums, draft, busy } = props;
  const file = useRef<HTMLInputElement>(null);
  const [problem, setProblem] = useState<string>();
  const one = songs.length === 1 ? songs[0] : undefined;
  const dirs = new Set(songs.map((song) => song.dir));
  const mine = albums.filter((album) => dirs.has(album.dir));
  const album = mine.length === 1 ? mine[0] : undefined;
  const whole = album && !album.single && album.songs.length === songs.length ? album : undefined;

  const hosts = mine.filter((item) => !item.single).length;

  const wrong = problemOf(draft);
  const steps = useMemo(
    () => (!wrong && changed(songs, draft).length ? retag(songs, draft) : undefined),
    [songs, draft, wrong],
  );
  const label = changeLabel(songs, draft);
  const apply = () => {
    if (steps && !busy) props.onEdit(steps, label.replace(/^Change/, "Changed"));
  };

  const fields: Field[] = [
    ...(one ? (["title"] as const) : []),
    "artist",
    "albumartist",
    "album",
    "year",
    "genre",
    ...(one && !album?.single ? (["track"] as const) : []),
    ...(album && !album.single ? (["disc"] as const) : []),
  ];
  const numbers = whole ? renumber(whole.songs) : [];
  // The cover belongs to the album, so one song speaks for all of it.
  const covered = !album ? undefined : album.single ? (one ?? undefined) : album.songs[0];
  const seconds = songs.reduce((sum, song) => sum + song.duration, 0);
  const bytes = songs.reduce((sum, song) => sum + song.size, 0);

  return (
    <>
      <div className="edit-covers">
        {mine.slice(0, 4).map((item) => (
          <Art key={item.dir} song={one && item.single ? one : item.songs[0]} single={item.single} />
        ))}
        <span className="grid content-end gap-1">
          {one && <PlayButton src={`/api/audio?track=${encodeURIComponent(one.path)}`} what={one.tags.title} />}
        </span>
      </div>
      <h2 className="t-head">
        {one
          ? one.tags.title
          : `${plural(songs.length, "song")}${mine.length > 1 && hosts ? ` on ${plural(hosts, "album")}` : ""}`}
      </h2>
      <p className="t-small quiet break-words">
        {album ? album.dir : "Only the fields you touch are written."}
        <br />
        {one && detailsOf({ bpm: one.tags.bpm, moods: one.tags.moods }) && (
          <>
            {detailsOf({ bpm: one.tags.bpm, moods: one.tags.moods })}
            <br />
          </>
        )}
        {one ? quality(one) : duration(seconds)}, {size(bytes)}
        {props.hidden > 0 && `. ${props.hidden} of them ${props.hidden === 1 ? "isn't" : "aren't"} shown right now`}
      </p>

      {props.found}

      <div className="mt-4">
        {fields.map((field) => (
          <FieldRow key={field} field={field} songs={songs} draft={draft} onDraft={props.onDraft} onApply={apply} />
        ))}
      </div>
      <Preview songs={songs} draft={draft} steps={steps} />
      {wrong && (
        <p className="mt-3 text-bad" role="alert">
          {wrong}
        </p>
      )}
      <div className="edit-acts">
        <button type="button" className="btn primary" disabled={!steps || busy} onClick={apply}>
          {label}
        </button>
      </div>

      <div className="edit-acts">
        <button type="button" className="link" onClick={props.onMove}>
          Move to… <kbd>M</kbd>
        </button>
        <button type="button" className="link" onClick={props.onPickUp}>
          Pick up <kbd>P</kbd>
        </button>
        <button type="button" className="link" onClick={props.onLink}>
          Paste a MusicBrainz link <kbd>L</kbd>
        </button>
        {covered && (
          <button type="button" className="link" disabled={busy} onClick={() => file.current?.click()}>
            {covered.cover === false ? "Add a cover…" : "Change the cover…"}
          </button>
        )}
        {covered && covered.cover === false && covered.tags.release && (
          <button type="button" className="link" disabled={busy} onClick={() => props.onCover([covered])}>
            Look in the Cover Art Archive
          </button>
        )}
        {numbers.length > 0 && whole && (
          <button
            type="button"
            className="link"
            disabled={busy}
            onClick={() => props.onEdit(numbers, `Numbered the songs of ${whole.name}`)}
          >
            Number them 1 to {whole.songs.length}
          </button>
        )}
        <button type="button" className="link" onClick={props.onNothing}>
          Select nothing <kbd>Esc</kbd>
        </button>
      </div>
      <input
        ref={file}
        type="file"
        accept="image/jpeg,image/png"
        hidden
        tabIndex={-1}
        aria-hidden="true"
        onChange={(event) => {
          const picked = event.currentTarget.files?.[0];
          event.currentTarget.value = "";
          if (!picked || !covered) return;
          setProblem(undefined);
          readPicture(picked).then(
            (picture) => props.onCover([covered], picture),
            (cause: Error) => setProblem(cause.message),
          );
        }}
      />
      {problem && <p className="mt-3 text-bad">{problem}</p>}
    </>
  );
}

/** What stands beside the shelf while nothing is selected. */
export function Suggestions({
  groups,
  songs,
  busy,
  onMerge,
}: {
  groups: { name: string; songs: number }[][];
  songs: number;
  busy: boolean;
  onMerge: (from: string, to: string) => void;
}) {
  const [all, setAll] = useState(false);
  const shown = all ? groups : groups.slice(0, 3);
  return (
    <>
      <h2 className="t-head">Nothing selected</h2>
      <p className="quiet mt-1">
        Click a song, or tick an album to change all of it. Whatever you do here can be undone.
      </p>
      {groups.length > 0 && songs > 0 && (
        <div className="edit-diff">
          <b>{faultNames.spelling}?</b>
          {shown.map(([right, ...others]) =>
            others.map((other) => (
              <div key={`${right.name}-${other.name}`} className="twin">
                <span>
                  {right.name} <span className="quiet">{plural(right.songs, "song")}</span>
                  <br />
                  {other.name} <span className="quiet">{plural(other.songs, "song")}</span>
                </span>
                <button type="button" className="btn" disabled={busy} onClick={() => onMerge(other.name, right.name)}>
                  Use “{right.name}” for both
                </button>
                <button
                  type="button"
                  className="link t-small"
                  disabled={busy}
                  onClick={() => onMerge(right.name, other.name)}
                >
                  Use “{other.name}” instead
                </button>
              </div>
            )),
          )}
          {!all && groups.length > 3 && (
            <button type="button" className="link mt-3" onClick={() => setAll(true)}>
              Show {groups.length - 3} more
            </button>
          )}
        </div>
      )}
    </>
  );
}
