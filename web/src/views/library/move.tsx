"use client";

import { useMemo, useRef, useState } from "react";
import { Modal } from "@/components/parts";
import { plural } from "@/lib/format";
import { type Album, move } from "@/lib/library";
import type { Song } from "@/lib/types";
import { cn } from "@/lib/utils";
import { Art } from "./shelf";

const most = 40;
const fold = (text: string) => text.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();

export function MoveDialog({
  songs,
  albums,
  open,
  onClose,
  onMove,
}: {
  songs: Song[];
  albums: Album[];
  open: boolean;
  onClose: () => void;
  onMove: (album: Album) => void;
}) {
  const [typed, setTyped] = useState("");
  const [at, setAt] = useState(0);
  const list = useRef<HTMLDivElement>(null);
  const targets = useMemo(() => {
    if (!open) return [];
    const words = fold(typed).split(/\s+/).filter(Boolean);
    return albums
      .filter((album) => {
        const text = fold(`${album.artist} ${album.name} ${album.year}`);
        return words.every((word) => text.includes(word));
      })
      .map((album) => ({ album, what: move(songs, album) }))
      .filter(({ what }) => what.steps.length > 0);
  }, [albums, songs, typed, open]);
  const shown = targets.slice(0, most);
  const now = Math.min(at, Math.max(0, shown.length - 1));
  const close = () => {
    setTyped("");
    setAt(0);
    onClose();
  };
  const choose = (album: Album) => {
    close();
    onMove(album);
  };

  return (
    <Modal
      open={open}
      onClose={close}
      title={`Move ${songs.length === 1 ? `“${songs[0].tags.title}”` : plural(songs.length, "song")} to…`}
    >
      <input
        className="field"
        aria-label="Artist or album"
        placeholder="A few letters of the artist or album"
        value={typed}
        // biome-ignore lint/a11y/noAutofocus: the dialog has one purpose, and it's this field.
        autoFocus
        onChange={(event) => {
          setTyped(event.target.value);
          setAt(0);
        }}
        onKeyDown={(event) => {
          if (event.key === "ArrowDown" || event.key === "ArrowUp") {
            event.preventDefault();
            const next = Math.max(0, Math.min(shown.length - 1, now + (event.key === "ArrowDown" ? 1 : -1)));
            setAt(next);
            list.current?.children[next]?.scrollIntoView({ block: "nearest" });
          } else if (event.key === "Enter" && shown[now]) {
            event.preventDefault();
            choose(shown[now].album);
          }
        }}
      />
      <div className="move-list" ref={list}>
        {shown.map(({ album, what }, index) => (
          <button
            key={album.dir}
            type="button"
            className={cn("pick", index === now && "on")}
            onClick={() => choose(album)}
          >
            <Art song={album.songs[0]} single={album.single} />
            <span className="min-w-0">
              {album.name}
              <span className="t-small quiet block">
                {album.artist}
                {album.year && !album.single ? `, ${album.year}` : ""}. {what.says}.
              </span>
            </span>
          </button>
        ))}
        {!shown.length && (
          <p className="quiet py-3">No album like that. For a new one, type its name into the Album field.</p>
        )}
        {targets.length > most && <p className="quiet t-small py-2">and {targets.length - most} more. Keep typing.</p>}
      </div>
    </Modal>
  );
}
