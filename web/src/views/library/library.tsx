"use client";

import Link from "next/link";
import { useCallback, useDeferredValue, useEffect, useMemo, useRef, useState } from "react";
import { Empty, Note, Skeleton } from "@/components/parts";
import { inChord, typing } from "@/lib/chord";
import { request, send } from "@/lib/client";
import { plural } from "@/lib/format";
import {
  type Album,
  byName,
  type Draft,
  type FaultKey,
  faultNames,
  faults,
  follow,
  move,
  portions,
  respell,
  search,
  shelve,
  singles,
  twins,
} from "@/lib/library";
import { useLive } from "@/lib/live";
import type { Effect, Linked, Retag, Song } from "@/lib/types";
import { cn } from "@/lib/utils";
import { Compare } from "./compare";
import { FoundCard } from "./details";
import { Editor, Suggestions } from "./editor";
import { HomesCard } from "./homes";
import { MoveDialog } from "./move";
import { AlbumRow } from "./shelf";

/** What was open and searched for, so that a look at another page loses nothing. */
const memory = { words: "", fault: undefined as FaultKey | undefined, artists: [] as string[], open: [] as string[] };

/** A search opens the albums it finds, unless that would be half the library. */
const mostOpen = 400;
/** Songs that get their details at once. Each part is one entry in the history. */
const portion = 100;
/** How long a drag rests on an artist before that shelf opens. */
const springDelay = 600;

const noSongs: ReadonlySet<string> = new Set();

interface Done {
  text: string;
  change?: number;
  paths: [string, string][];
}

export function LibraryView() {
  const { state, rev, reload, editing } = useLive();
  const [songs, setSongs] = useState<Song[]>();
  const [loadError, setLoadError] = useState<string>();

  const [words, setWords] = useState(memory.words);
  const [fault, setFault] = useState(memory.fault);
  const [artists, setArtists] = useState<ReadonlySet<string>>(new Set(memory.artists));
  const [open, setOpen] = useState<ReadonlySet<string>>(new Set(memory.open));

  const [selected, setSelected] = useState<ReadonlySet<string>>(noSongs);
  const [held, setHeld] = useState<ReadonlySet<string>>(noSongs);
  const [current, setCurrent] = useState<string>();
  const anchor = useRef<string>(undefined);
  const [draft, setDraft] = useState<Draft>({});
  const drafted = useRef(draft);
  drafted.current = draft;
  const [linking, setLinking] = useState(false);
  const [moving, setMoving] = useState(false);

  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState<Done>();
  const [problem, setProblem] = useState<string>();
  const [writing, setWriting] = useState<{ done: number; total: number }>();
  const stop = useRef(false);

  useEffect(() => {
    Object.assign(memory, { words, fault, artists: [...artists], open: [...open] });
  }, [words, fault, artists, open]);

  // --- the library -----------------------------------------------------------

  const working = useRef(false);
  const panel = useRef<HTMLElement>(null);
  const read = useCallback(() => request<Song[]>("/api/library"), []);
  // biome-ignore lint/correctness/useExhaustiveDependencies: the revision is the trigger.
  useEffect(() => {
    if (working.current) return; // the edit reads it itself, together with the new names
    let gone = false;
    read().then(
      (list) => {
        if (gone) return;
        setSongs(list);
        setLoadError(undefined);
      },
      (cause: Error) => !gone && setLoadError(cause.message),
    );
    return () => {
      gone = true;
    };
  }, [rev.library, read]);

  const all = songs ?? [];
  const albums = useMemo(() => shelve(songs ?? []), [songs]);
  const byDir = useMemo(() => new Map(albums.map((album) => [album.dir, album])), [albums]);
  const byPath = useMemo(() => new Map((songs ?? []).map((song) => [song.path, song])), [songs]);
  const odd = useMemo(() => faults(songs ?? []), [songs]);
  const spellings = useMemo(() => twins(songs ?? []), [songs]);
  const names = useMemo(() => {
    const some = (list: (string | undefined)[]) => [...new Set(list)].filter((name): name is string => Boolean(name));
    return {
      artists: some((songs ?? []).flatMap(({ tags }) => [tags.albumartist, tags.artist])).sort(byName),
      albums: some(albums.map((album) => (album.name === singles ? undefined : album.name))).sort(byName),
      genres: some((songs ?? []).map(({ tags }) => tags.genre)).sort(byName),
    };
  }, [songs, albums]);

  const typed = useDeferredValue(words);
  const found = useMemo(() => {
    const some = search(songs ?? [], typed);
    const only = fault && (odd.get(fault) ?? noSongs);
    return only ? some.filter((song) => only.has(song.path)) : some;
  }, [songs, typed, fault, odd]);
  const byArtist = useMemo(() => {
    const count = new Map<string, number>();
    for (const { tags } of found) count.set(tags.albumartist, (count.get(tags.albumartist) ?? 0) + 1);
    return [...count].sort((a, b) => byName(a[0], b[0]));
  }, [found]);
  const shown = useMemo(() => {
    // An artist that the search has ruled out would leave an empty page.
    const some = found.filter(({ tags }) => artists.has(tags.albumartist));
    return some.length || !artists.size ? (artists.size ? some : found) : [];
  }, [found, artists]);
  const shelf = useMemo(() => shelve(shown), [shown]);
  const searching = Boolean(typed.trim() || fault);
  const openAll = searching && shown.length <= mostOpen;
  const isOpen = useCallback((dir: string) => openAll || open.has(dir), [openAll, open]);
  /** The songs on the page, from top to bottom. */
  const visible = useMemo(
    () => shelf.flatMap((album) => (isOpen(album.dir) ? album.songs.map((song) => song.path) : [])),
    [shelf, isOpen],
  );

  const picked = useMemo(() => all.filter((song) => selected.has(song.path)), [all, selected]);
  const shownPaths = useMemo(() => new Set(shown.map((song) => song.path)), [shown]);
  const hidden = picked.filter((song) => !shownPaths.has(song.path)).length;
  // In the order of the shelf, which is the order they get their numbers in.
  const inShelfOrder = useCallback(
    (paths: ReadonlySet<string>) => albums.flatMap((album) => album.songs.filter((song) => paths.has(song.path))),
    [albums],
  );

  // --- selecting -------------------------------------------------------------

  const select = useCallback((paths: ReadonlySet<string>) => {
    setSelected(paths);
    setDraft({});
    setProblem(undefined);
    setLinking(false);
  }, []);

  const onSong = useCallback(
    (path: string, { shift, add }: { shift: boolean; add: boolean }) => {
      const from = anchor.current === undefined ? -1 : visible.indexOf(anchor.current);
      const to = visible.indexOf(path);
      let next: Set<string>;
      if (shift && from >= 0 && to >= 0) {
        next = new Set(add ? selected : []);
        for (const each of visible.slice(Math.min(from, to), Math.max(from, to) + 1)) next.add(each);
      } else {
        anchor.current = path;
        next = new Set(add ? selected : []);
        if (add && selected.has(path)) next.delete(path);
        else next.add(path);
      }
      setCurrent(path);
      select(next);
    },
    [visible, selected, select],
  );

  const onAlbum = useCallback(
    (album: Album) => {
      const next = new Set(selected);
      const full = album.songs.every((song) => next.has(song.path));
      for (const song of album.songs) {
        if (full) next.delete(song.path);
        else next.add(song.path);
      }
      select(next);
    },
    [selected, select],
  );

  const onToggle = useCallback((dir: string) => {
    setOpen((now) => {
      const next = new Set(now);
      if (!next.delete(dir)) next.add(dir);
      return next;
    });
  }, []);

  // --- changing --------------------------------------------------------------

  /** Runs a change, reads the library again and follows the songs to their new names. */
  const run = useCallback(
    async (what: () => Promise<{ said: string; change?: number; paths: [string, string][] }>) => {
      if (working.current) return;
      working.current = true;
      const written = drafted.current;
      setBusy(true);
      setProblem(undefined);
      setDone(undefined);
      try {
        const { said, change, paths } = await what();
        const list = await read();
        const dirs = new Set(list.map((song) => song.dir));
        const folder = (path: string) => path.slice(0, path.lastIndexOf("/"));
        setSongs(list);
        setSelected((now) => follow(now, paths));
        setCurrent((now) => now && [...follow([now], paths)][0]);
        if (anchor.current) anchor.current = [...follow([anchor.current], paths)][0];
        setHeld(noSongs);
        // What somebody typed in the meantime is still theirs to apply.
        setDraft((now) => (now === written ? {} : now));
        setLinking(false);
        // Whatever was open stays open under its new name.
        setOpen((now) => {
          const next = new Set([...now].filter((dir) => dirs.has(dir)));
          for (const [from, to] of paths) if (now.has(folder(from))) next.add(folder(to));
          return next;
        });
        const there = new Set(list.map((song) => song.tags.albumartist));
        setArtists((now) => {
          if (!now.size) return now;
          const next = new Set([...now].filter((name) => there.has(name)));
          const at = new Map(list.map((song) => [song.path, song.tags.albumartist]));
          for (const [, to] of paths) next.add(at.get(to) as string);
          next.delete(undefined as unknown as string);
          return next;
        });
        setDone({ text: said, change, paths });
        // Out of the field, so that Z undoes instead of typing a z.
        if (drafted.current === written && typing(document.activeElement))
          panel.current?.focus({ preventScroll: true });
      } catch (cause) {
        setProblem(cause instanceof Error ? cause.message : String(cause));
      } finally {
        working.current = false;
        setBusy(false);
        reload();
      }
    },
    [read, reload],
  );

  const onEdit = useCallback(
    (steps: Retag[], said: string) =>
      run(async () => {
        const effect = await send<Effect>("POST", "/api/library/edit", { steps });
        return { said, change: effect.change, paths: effect.paths };
      }),
    [run],
  );

  const moveTo = useCallback(
    (list: Song[], album: Album, before?: Song) => {
      const { steps, says } = move(list, album, before);
      if (!steps.length) return setProblem(`${says}.`);
      setOpen((now) => new Set(now).add(album.dir));
      onEdit(steps, says.replace(" becomes ", " is now ").replace(" become ", " are now "));
    },
    [onEdit],
  );

  const onCover = (list: Song[], picture?: string) =>
    run(async () => {
      const effect = await send<Effect>("POST", "/api/library/cover", {
        songs: list.map((song) => song.path),
        picture,
      });
      const { tags, dir } = list[0];
      const album = byDir.get(dir);
      return {
        said: `New cover for ${album && !album.single ? album.name : tags.title}`,
        change: effect.change,
        paths: effect.paths,
      };
    });

  /** Sends songs in portions. Each one is an entry in the history. */
  const inPortions = (address: string, chosen: Song[], did: (songs: string) => string) =>
    run(async () => {
      const parts = portions(
        chosen.map((song) => song.path),
        portion,
      );
      stop.current = false;
      let songs = 0;
      let change: number | undefined;
      let paths: [string, string][] = [];
      try {
        for (const part of parts) {
          if (stop.current) break;
          setWriting({ done: songs, total: chosen.length });
          const effect = await send<Effect>("POST", address, { songs: part });
          songs += effect.songs;
          change = effect.change;
          paths = [...paths, ...effect.paths];
        }
      } catch (cause) {
        if (!songs) throw cause; // or else it says that nothing was changed
        const why = cause instanceof Error ? cause.message : String(cause);
        return { said: `${did(plural(songs, "song"))}, then it stopped: ${why}`, paths };
      } finally {
        setWriting(undefined);
      }
      // Undo takes back one entry, so it's only offered where that is everything.
      return { said: did(plural(songs, "song")), change: parts.length === 1 ? change : undefined, paths };
    });

  const onDetails = (list: Song[]) =>
    inPortions(
      "/api/library/details",
      list.filter((song) => song.found),
      (songs) => `Wrote the details of ${songs}`,
    );

  const onHomes = (list: Song[]) =>
    inPortions(
      "/api/library/albums",
      list.filter((song) => song.home),
      (songs) => `Moved ${songs} to ${songs === "1 song" ? "its album" : "their albums"}`,
    );

  const onUse = (link: string, only: string[], answer: Linked) =>
    run(async () => {
      const effect = await send<Effect>("POST", "/api/library/link", {
        link,
        songs: picked.map((song) => song.path),
        only,
      });
      return {
        said: `Matched ${plural(only.length, "song")} with ${answer.title} on MusicBrainz`,
        change: effect.change,
        paths: effect.paths,
      };
    });

  const onMerge = (from: string, to: string) => {
    const steps = respell(all, from, to);
    setArtists((now) => (now.has(from) ? new Set([...now].filter((name) => name !== from)).add(to) : now));
    onEdit(steps, `Renamed ${from} to ${to}`);
  };

  const last = state?.last;
  const undoable = last && last.kind !== "undo" && !last.undone ? last : undefined;
  const undo = useCallback(() => {
    // The song's own name wins over the title of the change, if it's the one from here.
    const mine = done?.change !== undefined && (!undoable || undoable.id <= done.change) ? done : undefined;
    const id = mine?.change ?? undoable?.id;
    if (id === undefined) return;
    run(async () => {
      await send("POST", `/api/history/${id}/undo`);
      return {
        said: mine ? "Took that back" : `Took back ${undoable?.title}`,
        paths: (mine?.paths ?? []).map(([from, to]) => [to, from]),
      };
    });
  }, [done, undoable, run]);

  // --- dragging --------------------------------------------------------------

  const dragged = useRef<Song[]>([]);
  const [over, setOver] = useState<{ dir: string; at: string }>();
  const [hint, setHint] = useState<string>();
  const [spring, setSpring] = useState<string>();
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  const endDrag = useCallback(() => {
    dragged.current = [];
    clearTimeout(timer.current);
    setOver(undefined);
    setHint(undefined);
    setSpring(undefined);
  }, []);
  useEffect(() => () => clearTimeout(timer.current), []);
  useEffect(() => {
    if (!hint) return;
    // The row that a drag started from may be gone by now, and then nobody hears
    // it end. The pointer moves again only once the drag is over.
    window.addEventListener("dragend", endDrag);
    window.addEventListener("pointermove", endDrag);
    return () => {
      window.removeEventListener("dragend", endDrag);
      window.removeEventListener("pointermove", endDrag);
    };
  }, [hint, endDrag]);

  /** What lies under the pointer: a song, or an album as a whole. */
  const target = (event: React.DragEvent): { album: Album; before?: Song } | undefined => {
    if (!(event.target instanceof Element)) return undefined;
    const album = byDir.get(event.target.closest<HTMLElement>("[data-dir]")?.dataset.dir ?? "");
    if (!album) return undefined;
    const path = event.target.closest<HTMLElement>("[data-song]")?.dataset.song;
    return { album, before: !album.single && path ? byPath.get(path) : undefined };
  };

  const onDragStart = (event: React.DragEvent) => {
    const path = event.target instanceof Element ? event.target.closest<HTMLElement>("[data-song]")?.dataset.song : "";
    const song = path && byPath.get(path);
    if (!song || busy) return event.preventDefault();
    dragged.current = selected.has(song.path) ? inShelfOrder(selected) : [song];
    event.dataTransfer.effectAllowed = "move";
    event.dataTransfer.setData("text/plain", plural(dragged.current.length, "song"));
    if (dragged.current.length > 1) {
      const badge = document.createElement("div");
      badge.className = "drag-badge";
      badge.textContent = plural(dragged.current.length, "song");
      document.body.append(badge);
      event.dataTransfer.setDragImage(badge, -12, -8);
      setTimeout(() => badge.remove());
    }
  };
  const onDragOver = (event: React.DragEvent) => {
    if (!dragged.current.length) return;
    const place = target(event);
    if (!place) {
      if (over) setOver(undefined);
      setHint("Take it to an album, or between two songs");
      return;
    }
    event.preventDefault();
    const at = place.before?.path ?? place.album.dir;
    if (over?.at === at) return;
    setOver({ dir: place.album.dir, at });
    setHint(`Let go: ${move(dragged.current, place.album, place.before).says}`);
  };
  const onDrop = (event: React.DragEvent) => {
    const place = target(event);
    if (!dragged.current.length || !place) return;
    event.preventDefault();
    const list = dragged.current;
    endDrag();
    moveTo(list, place.album, place.before);
  };
  const onSpring = (artist: string | undefined) => {
    if (!dragged.current.length || spring === (artist ?? "")) return;
    clearTimeout(timer.current);
    setSpring(artist ?? "");
    setOver(undefined);
    setHint(artist ? `Wait a moment to open ${artist}` : "Wait a moment to see everyone");
    timer.current = setTimeout(() => {
      setArtists(new Set(artist ? [artist] : []));
      setSpring(undefined);
      setHint("Take it to an album, or between two songs");
    }, springDelay);
  };
  const overArtists = (event: React.DragEvent) => {
    const row = event.target instanceof Element && event.target.closest<HTMLElement>("[data-artist]");
    if (row) onSpring(row.dataset.artist || undefined);
  };
  const offSpring = () => {
    clearTimeout(timer.current);
    setSpring(undefined);
  };

  // --- keys ------------------------------------------------------------------

  const list = useRef<HTMLDivElement>(null);
  const searchField = useRef<HTMLInputElement>(null);
  const step = (by: number, shift: boolean) => {
    if (!visible.length) return;
    const now = current ? visible.indexOf(current) : -1;
    const next = visible[Math.max(0, Math.min(visible.length - 1, now < 0 ? 0 : now + by))];
    onSong(next, { shift, add: false });
    list.current?.querySelector<HTMLElement>(`[data-song="${CSS.escape(next)}"] input`)?.focus({ preventScroll: true });
  };
  // On a narrow window the editor opens over the list. The song stays in sight.
  useEffect(() => {
    if (current && selected.has(current))
      list.current?.querySelector(`[data-song="${CSS.escape(current)}"]`)?.scrollIntoView({ block: "nearest" });
  }, [current, selected]);
  const back = () => {
    if (linking) setLinking(false);
    else if (held.size) setHeld(noSongs);
    else if (selected.size) select(noSongs);
    else if (fault) setFault(undefined);
    else if (words) setWords("");
    else if (artists.size) setArtists(new Set());
    else return false;
    return true;
  };
  const press = (event: KeyboardEvent): boolean => {
    const key = event.key.toLowerCase();
    if ((event.metaKey || event.ctrlKey) && key === "a") {
      select(new Set(shown.map((song) => song.path)));
      return true;
    }
    if (event.metaKey || event.ctrlKey || event.altKey) return false;
    if (event.key === "Escape") return back();
    if (key === "/") {
      searchField.current?.focus();
      return true;
    }
    if (key === "z") {
      undo();
      return true;
    }
    if (linking) return false;
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      step(event.key === "ArrowDown" ? 1 : -1, event.shiftKey);
      return true;
    }
    if (!picked.length) return false;
    if (key === "m") setMoving(true);
    else if (key === "p") {
      setHeld(new Set(selected));
      select(noSongs);
    } else if (key === "l") setLinking(true);
    else if (
      event.key === "F2" ||
      (event.key === "Enter" && !(event.target instanceof HTMLElement && event.target.closest("button, a")))
    )
      (document.getElementById("lib-title") ?? document.getElementById("lib-artist"))?.focus();
    else return false;
    return true;
  };
  useEffect(() => {
    const down = (event: KeyboardEvent) => {
      if (inChord() || typing(event.target) || document.querySelector("[role=dialog],[role=alertdialog]")) return;
      if (!press(event)) return;
      event.preventDefault();
      event.stopImmediatePropagation(); // the page around has a meaning for some of these, too
    };
    window.addEventListener("keydown", down, true);
    return () => window.removeEventListener("keydown", down, true);
  });

  // --- drawing ---------------------------------------------------------------

  const isSelected = useCallback((path: string) => selected.has(path), [selected]);
  const isHeld = useCallback((path: string) => held.has(path), [held]);
  const strays = odd.get("stray") ?? noSongs;
  const stray = useCallback((path: string) => strays.has(path), [strays]);
  const onPut = useCallback(
    (dir: string) => {
      const album = byDir.get(dir);
      if (album) moveTo(inShelfOrder(held), album);
    },
    [byDir, held, inShelfOrder, moveTo],
  );

  if (!songs) {
    return loadError ? <Note kind="bad" title={loadError} /> : <Skeleton label="Reading the library" />;
  }
  if (!songs.length) {
    return (
      <Empty title="Nothing on the shelf yet">
        <p className="lede">
          Every song that sleeve files shows up here, with its tags and its cover, ready to change.
        </p>
        <p>
          <Link className="btn primary" href="/">
            Drop some music
          </Link>
        </p>
      </Empty>
    );
  }

  const heldSongs = held.size ? inShelfOrder(held) : [];
  const albumCount = shelf.filter((album) => !album.single).length;
  let artist = "";

  const says = (
    <div role="status">
      {busy && (
        <p className="said">
          {writing && writing.total > portion ? (
            <>
              Writing and checking song {(writing.done + (editing?.done ?? 0)).toLocaleString("en")} of{" "}
              {writing.total.toLocaleString("en")}. Keep this page open.{" "}
              <button
                type="button"
                className="link"
                onClick={() => {
                  stop.current = true;
                }}
              >
                Stop after these
              </button>
            </>
          ) : editing && editing.total > 1 ? (
            `Writing and checking song ${Math.min(editing.done + 1, editing.total)} of ${editing.total}…`
          ) : (
            "Writing and checking…"
          )}
        </p>
      )}
      {!busy && done && (
        <p className="said">
          {done.text}.{" "}
          {done.change !== undefined && (
            <button type="button" className="link" onClick={undo}>
              Undo <kbd>Z</kbd>
            </button>
          )}
        </p>
      )}
      {!busy && problem && (
        <div className="mb-4">
          <Note kind="bad" title={problem}>
            Nothing was changed.
          </Note>
        </div>
      )}
    </div>
  );

  return (
    <div className="library">
      <h1 className="sr">Library</h1>
      <div className="lib-top">
        <input
          ref={searchField}
          className="field"
          type="search"
          placeholder="Find an artist, album or song"
          aria-label="Find an artist, album or song"
          value={words}
          onChange={(event) => setWords(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === "Escape") {
              if (words) setWords("");
              else event.currentTarget.blur();
            }
          }}
        />
        <span className="quiet t-small num" aria-live="polite">
          {plural(shown.length, "song")}, {plural(albumCount, "album")}
        </span>
        {shown.length > 0 && (searching || artists.size > 0) && (
          <button
            type="button"
            className="link t-small"
            onClick={() => select(new Set(shown.map((song) => song.path)))}
          >
            Select all {shown.length.toLocaleString("en")}
          </button>
        )}
      </div>
      <fieldset className="lib-faults">
        <legend className="sr">Show only songs with a flaw</legend>
        {(Object.keys(faultNames) as FaultKey[])
          .filter((key) => odd.has(key) || key === fault)
          .map((key) => (
            <button
              key={key}
              type="button"
              aria-pressed={fault === key}
              onClick={() => setFault(fault === key ? undefined : key)}
            >
              {faultNames[key]} <b className="num">{(odd.get(key)?.size ?? 0).toLocaleString("en")}</b>
            </button>
          ))}
      </fieldset>

      {loadError && <Note kind="bad" title={loadError} />}

      <div className={cn("lib-cols", picked.length > 0 && "has", linking && "linking")}>
        <nav
          className="lib-artists"
          aria-label="Artists"
          onDragEnter={overArtists}
          onDragOver={overArtists}
          onDragLeave={(event) => {
            if (!(event.relatedTarget instanceof Node && event.currentTarget.contains(event.relatedTarget)))
              offSpring();
          }}
        >
          <button
            type="button"
            data-artist=""
            className={cn("pick", spring === "" && "spring")}
            aria-current={!artists.size ? "true" : undefined}
            onClick={() => setArtists(new Set())}
          >
            <span>All artists</span>
            <small className="num">{found.length.toLocaleString("en")}</small>
          </button>
          {byArtist.map(([name, count]) => (
            <button
              key={name}
              type="button"
              data-artist={name}
              className={cn("pick", spring === name && "spring")}
              aria-current={artists.has(name) ? "true" : undefined}
              onClick={(event) => {
                if (event.metaKey || event.ctrlKey) {
                  const next = new Set(artists);
                  if (!next.delete(name)) next.add(name);
                  setArtists(next);
                } else setArtists(new Set(artists.size === 1 && artists.has(name) ? [] : [name]));
              }}
            >
              <span>{name}</span>
              <small className="num">{count}</small>
            </button>
          ))}
        </nav>

        {linking && picked.length > 0 ? (
          <div>
            {says}
            <Compare songs={inShelfOrder(selected)} busy={busy} onUse={onUse} onBack={() => setLinking(false)} />
          </div>
        ) : (
          <>
            {/* biome-ignore lint/a11y/noStaticElementInteractions: each song has a checkbox, and "Move to…" does what dragging does. */}
            {/* biome-ignore lint/a11y/useKeyWithClickEvents: arrow keys and the checkboxes do the same. */}
            <div
              ref={list}
              className="lib-shelf"
              onClick={(event) => {
                if (!(event.target instanceof Element)) return;
                const path = event.target.closest<HTMLElement>("[data-song]")?.dataset.song;
                if (!path) return;
                const box = event.target instanceof HTMLInputElement;
                onSong(path, { shift: event.shiftKey, add: box || event.metaKey || event.ctrlKey });
              }}
              onDoubleClick={(event) => {
                if (event.target instanceof Element && event.target.closest("[data-song]"))
                  document.querySelector<HTMLInputElement>("#lib-title")?.select();
              }}
              onDragStart={onDragStart}
              onDragEnter={onDragOver}
              onDragOver={onDragOver}
              onDrop={onDrop}
              onDragEnd={endDrag}
            >
              {shelf.map((album) => {
                const head = album.artist !== artist;
                artist = album.artist;
                const has = album.songs.some((song) => selected.has(song.path) || held.has(song.path));
                return (
                  <div key={album.dir} className="contents">
                    {head && (
                      <h2 className="lib-who">
                        {album.artist}
                        <button
                          type="button"
                          className="link t-small quiet"
                          onClick={() =>
                            select(
                              new Set(
                                shown.filter((song) => song.tags.albumartist === album.artist).map((song) => song.path),
                              ),
                            )
                          }
                        >
                          Select all {(byArtist.find(([name]) => name === album.artist)?.[1] ?? 0).toLocaleString("en")}
                        </button>
                      </h2>
                    )}
                    <AlbumRow
                      album={album}
                      open={isOpen(album.dir)}
                      marks={
                        has
                          ? album.songs
                              .map((song) => (selected.has(song.path) ? 1 : 0) + (held.has(song.path) ? 2 : 0))
                              .join("")
                          : ""
                      }
                      isSelected={isSelected}
                      isHeld={isHeld}
                      current={current?.startsWith(`${album.dir}/`) ? current : undefined}
                      over={over?.dir === album.dir ? over.at : undefined}
                      holding={held.size > 0}
                      stray={stray}
                      onToggle={onToggle}
                      onAlbum={onAlbum}
                      onSong={onSong}
                      onPut={onPut}
                    />
                  </div>
                );
              })}
              {!shelf.length && (
                <div className="empty">
                  <p>
                    Nothing fits that.{" "}
                    <button
                      type="button"
                      className="link"
                      onClick={() => {
                        setWords("");
                        setFault(undefined);
                        setArtists(new Set());
                      }}
                    >
                      Show everything
                    </button>
                  </p>
                </div>
              )}
            </div>
            <aside ref={panel} tabIndex={-1} className="lib-panel" aria-label="Change what's selected">
              {says}
              {picked.length > 0 ? (
                <Editor
                  songs={picked}
                  albums={albums}
                  hidden={hidden}
                  draft={draft}
                  busy={busy}
                  onDraft={setDraft}
                  onEdit={onEdit}
                  onCover={onCover}
                  onMove={() => setMoving(true)}
                  onPickUp={() => {
                    setHeld(new Set(selected));
                    select(noSongs);
                  }}
                  onLink={() => setLinking(true)}
                  onNothing={() => select(noSongs)}
                  found={
                    <>
                      <HomesCard songs={picked} busy={busy} onMove={onHomes} />
                      <FoundCard songs={picked} busy={busy} onWrite={onDetails} />
                    </>
                  }
                />
              ) : (
                <>
                  <Suggestions groups={spellings} songs={all.length} busy={busy} onMerge={onMerge} />
                  <HomesCard
                    songs={shown}
                    busy={busy}
                    searched={state?.searched}
                    onMove={onHomes}
                    onShow={fault === "home" ? undefined : () => setFault("home")}
                  />
                  <FoundCard
                    songs={shown}
                    busy={busy}
                    lookup={state?.lookup}
                    onWrite={onDetails}
                    onShow={fault === "found" ? undefined : () => setFault("found")}
                  />
                </>
              )}
            </aside>
          </>
        )}
      </div>

      {(hint || heldSongs.length > 0) && (
        <div className={cn("lib-strip", hint && "pointer-events-none")} role="status">
          <span>
            {hint ??
              `${heldSongs.length === 1 ? `“${heldSongs[0].tags.title}”` : plural(heldSongs.length, "song")} picked up. Go to the album and press “Put here”.`}
          </span>
          {!hint && (
            <button type="button" className="link" onClick={() => setHeld(noSongs)}>
              Put back
            </button>
          )}
        </div>
      )}
      {picked.length > 0 && (
        <MoveDialog
          songs={picked}
          albums={albums}
          open={moving}
          onClose={() => setMoving(false)}
          onMove={(album) => moveTo(inShelfOrder(selected), album)}
        />
      )}

      <datalist id="lib-artists">
        {names.artists.map((name) => (
          <option key={name} value={name} />
        ))}
      </datalist>
      <datalist id="lib-albums">
        {names.albums.map((name) => (
          <option key={name} value={name} />
        ))}
      </datalist>
      <datalist id="lib-genres">
        {names.genres.map((name) => (
          <option key={name} value={name} />
        ))}
      </datalist>
    </div>
  );
}
