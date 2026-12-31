"use client";

import { plural } from "@/lib/format";
import { finds } from "@/lib/library";
import type { Song, State } from "@/lib/types";

/** What sleeve found out about songs, and the button that writes it into them. */
export function FoundCard({
  songs,
  busy,
  lookup,
  onWrite,
  onShow,
}: {
  songs: Song[];
  busy: boolean;
  lookup?: State["lookup"];
  onWrite: (songs: Song[]) => void;
  onShow?: () => void;
}) {
  const some = songs.filter((song) => song.found);
  const looking = lookup && lookup.done < lookup.total;
  if (!some.length && !looking) return null;
  return (
    <section className="edit-diff" aria-label="New details">
      {some.length > 0 && (
        <>
          <b>New details for {plural(some.length, "song")}</b>
          {finds(some).map(({ name, songs: count, values }) => (
            <p key={name}>
              {name}: <b>{values.slice(0, 4).join(", ")}</b>
              {values.length > 4 && <span className="quiet"> and {values.length - 4} more</span>}
              {some.length > 1 && <span className="quiet"> on {plural(count, "song")}</span>}
            </p>
          ))}
          <p className="t-small quiet">
            From ListenBrainz and AcousticBrainz. Only empty fields are filled, and the sound stays the same.
          </p>
          <div className="edit-acts">
            <button type="button" className="btn" disabled={busy} onClick={() => onWrite(some)}>
              {some.length === 1 ? "Write them into the song" : `Write them into ${plural(some.length, "song")}`}
            </button>
            {onShow && (
              <button type="button" className="link" onClick={onShow}>
                Look at them first
              </button>
            )}
          </div>
        </>
      )}
      {looking && (
        <p className="t-small quiet num">
          Looking up genre, tempo and mood: {lookup.done.toLocaleString("en")} of {plural(lookup.total, "song")}
        </p>
      )}
    </section>
  );
}
