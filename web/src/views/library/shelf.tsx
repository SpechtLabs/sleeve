"use client";

import { memo, useEffect, useRef } from "react";
import { Cover } from "@/components/parts";
import { clock, codecName, plural } from "@/lib/format";
import { type Album, detailsOf } from "@/lib/library";
import type { Song } from "@/lib/types";
import { cn } from "@/lib/utils";

/** The picture of an album or a single. The size makes a new cover a new address. */
export function coverOf(song: Song, single: boolean): string | undefined {
  if (song.cover === false) return undefined;
  const what = single ? `track=${encodeURIComponent(song.path)}` : `dir=${encodeURIComponent(song.dir)}`;
  return `/api/cover?${what}&v=${song.size}`;
}

/** An empty frame says "no cover" better than a drawn one, here where covers are looked after. */
export function Art({ song, single, className }: { song: Song; single: boolean; className?: string }) {
  if (song.cover === false) return <span className={cn("cover bare", className)} aria-hidden="true" />;
  return (
    <Cover
      className={className}
      seed={`${song.tags.albumartist} - ${single ? song.tags.title : song.tags.album}`}
      src={coverOf(song, single)}
    />
  );
}

function Half({ all, some, label, onChange }: { all: boolean; some: boolean; label: string; onChange: () => void }) {
  const box = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (box.current) box.current.indeterminate = some && !all;
  }, [some, all]);
  return <input ref={box} type="checkbox" className="check" aria-label={label} checked={all} onChange={onChange} />;
}

export interface AlbumProps {
  album: Album;
  open: boolean;
  /** Paths that are selected, picked up or current, joined. Only a change in here draws the album again. */
  marks: string;
  isSelected: (path: string) => boolean;
  isHeld: (path: string) => boolean;
  current?: string;
  /** Where a drag would land in this album: a song's path, or the folder for the end. */
  over?: string;
  holding: boolean;
  stray: (path: string) => boolean;
  onToggle: (dir: string) => void;
  onAlbum: (album: Album) => void;
  onSong: (path: string, how: { shift: boolean; add: boolean }) => void;
  onPut: (dir: string) => void;
}

const facts = (album: Album) => {
  const codecs = [...new Set(album.songs.map((song) => codecName(song.codec)))].join(" and ");
  return { songs: plural(album.songs.length, "song"), codecs };
};

function Row({ song, props }: { song: Song; props: AlbumProps }) {
  const { tags, path } = song;
  const selected = props.isSelected(path);
  return (
    <li
      className={cn(
        "song",
        selected && "sel",
        props.isHeld(path) && "held",
        props.over === path && "over",
        props.current === path && "cur",
      )}
      draggable
      data-song={path}
    >
      <input
        type="checkbox"
        className="check"
        aria-label={`Select ${tags.title}`}
        checked={selected}
        tabIndex={props.current === path ? 0 : -1}
        onChange={() => {}}
      />
      <span className="num quiet">
        {(tags.disctotal ?? 0) > 1 && `${tags.disc}-`}
        {tags.track || ""}
      </span>
      <span className="tt">
        {tags.title}
        {tags.artist !== tags.albumartist && <span className="quiet"> {tags.artist}</span>}
      </span>
      <span className="t-small flags">
        {!tags.year && <span className="miss">no year</span>}
        {props.stray(path) && <span className="miss">also on an album</span>}
        {props.album.single && song.cover === false && <span className="miss">no cover</span>}
        {song.found && (
          <span className="quiet" title={`sleeve found: ${detailsOf(song.found)}`}>
            + {detailsOf(song.found)}
          </span>
        )}
        {song.damaged && <span className="miss">damaged</span>}
      </span>
      <span className="num quiet t-small">{clock(song.duration)}</span>
    </li>
  );
}

export const AlbumRow = memo(
  function AlbumRow(props: AlbumProps) {
    const { album, open } = props;
    const chosen = album.songs.filter((song) => props.isSelected(song.path)).length;
    const { songs, codecs } = facts(album);
    const first = album.songs[0];
    return (
      <div className={cn("alb", props.over === album.dir && "over")} data-dir={album.dir}>
        <div className="alb-head">
          <Half
            all={chosen === album.songs.length}
            some={chosen > 0}
            label={`Select all songs of ${album.single ? `${album.artist}'s singles` : album.name}`}
            onChange={() => props.onAlbum(album)}
          />
          <Art song={first} single={album.single} />
          <button type="button" className="alb-name" aria-expanded={open} onClick={() => props.onToggle(album.dir)}>
            <span>{album.name}</span>
            <span className="t-small quiet">
              {!album.single && <>{album.year || <span className="miss">no year</span>} · </>}
              {songs} · {codecs}
              {!album.single && first.cover === false && (
                <>
                  {" "}
                  · <span className="miss">no cover</span>
                </>
              )}
            </span>
          </button>
          {props.holding && (
            <button type="button" className="btn put" onClick={() => props.onPut(album.dir)}>
              Put here
            </button>
          )}
        </div>
        {open && (
          <ul>
            {album.songs.map((song) => (
              <Row key={song.path} song={song} props={props} />
            ))}
          </ul>
        )}
      </div>
    );
  },
  (a, b) =>
    a.album === b.album &&
    a.open === b.open &&
    a.marks === b.marks &&
    a.current === b.current &&
    a.over === b.over &&
    a.holding === b.holding &&
    a.stray === b.stray &&
    a.onSong === b.onSong &&
    a.onAlbum === b.onAlbum &&
    a.onPut === b.onPut,
);
