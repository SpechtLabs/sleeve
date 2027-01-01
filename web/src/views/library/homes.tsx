"use client";

import { plural } from "@/lib/format";
import { homes } from "@/lib/library";
import type { Song, State } from "@/lib/types";

const named = 4;

/** The albums that sleeve found for singles, and the button that moves them there. */
export function HomesCard({
  songs,
  busy,
  searched,
  onMove,
  onShow,
}: {
  songs: Song[];
  busy: boolean;
  searched?: State["searched"];
  onMove: (songs: Song[]) => void;
  onShow?: () => void;
}) {
  const some = songs.filter((song) => song.home);
  const looking = searched && searched.done < searched.total;
  if (!some.length && !looking) return null;
  const albums = homes(some);
  return (
    <section className="edit-diff" aria-label="Albums for singles">
      {some.length > 0 && (
        <>
          <b>
            {plural(some.length, "single")} {some.length === 1 ? "belongs" : "belong"} to{" "}
            {albums.length === 1 ? "an album" : plural(albums.length, "album")}
          </b>
          {albums.slice(0, named).map(({ name, songs: count }) => (
            <p key={name}>
              {name}
              {count > 1 && <span className="quiet"> {plural(count, "song")}</span>}
            </p>
          ))}
          {albums.length > named && <p className="quiet">and {plural(albums.length - named, "more album")}</p>}
          <p className="t-small quiet">Playlists and ratings stay with the songs.</p>
          <div className="edit-acts">
            <button type="button" className="btn" disabled={busy} onClick={() => onMove(some)}>
              {some.length === 1 ? "Move it there" : `Move ${plural(some.length, "single")}`}
            </button>
            {onShow && (
              <button type="button" className="link" onClick={onShow}>
                {some.length === 1 ? "Look at it first" : "Look at them first"}
              </button>
            )}
          </div>
        </>
      )}
      {looking && (
        <p className="t-small quiet num">
          Looking for the albums of your singles: {searched.done.toLocaleString("en")} of{" "}
          {searched.total.toLocaleString("en")}
        </p>
      )}
    </section>
  );
}
