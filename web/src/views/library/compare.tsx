"use client";

import { useEffect, useRef, useState } from "react";
import { Note } from "@/components/parts";
import { send } from "@/lib/client";
import { clock, plural } from "@/lib/format";
import { disagreements, fieldOf } from "@/lib/library";
import type { Linked, Song } from "@/lib/types";
import { cn } from "@/lib/utils";

const searchLink = (songs: Song[]) => {
  const { tags } = songs[0];
  const [what, type] = songs.length > 1 ? [tags.album, "release"] : [tags.title, "recording"];
  return `https://musicbrainz.org/search?type=${type}&query=${encodeURIComponent(`${what} ${tags.artist}`)}`;
};

/** Your songs beside what a MusicBrainz link says about them, song by song. */
export function Compare({
  songs,
  busy,
  onUse,
  onBack,
}: {
  songs: Song[];
  busy: boolean;
  onUse: (link: string, only: string[], answer: Linked) => void;
  onBack: () => void;
}) {
  const [link, setLink] = useState("");
  const [answer, setAnswer] = useState<Linked>();
  const [asked, setAsked] = useState("");
  const [problem, setProblem] = useState<string>();
  const [waiting, setWaiting] = useState(false);
  const [without, setWithout] = useState<ReadonlySet<string>>(new Set());
  const field = useRef<HTMLInputElement>(null);
  useEffect(() => field.current?.focus(), []);

  const [slow, setSlow] = useState(false);
  useEffect(() => {
    if (!waiting) return setSlow(false);
    const timer = setTimeout(() => setSlow(true), 8000);
    return () => clearTimeout(timer);
  }, [waiting]);

  const compare = (text = link) => {
    if (!text.trim() || waiting) return;
    setWaiting(true);
    setProblem(undefined);
    send<Linked>("POST", "/api/library/compare", { link: text, songs: songs.map((song) => song.path) }).then(
      (found) => {
        setAnswer(found);
        setAsked(text);
        // What doesn't fit stays as it is, unless you say otherwise.
        setWithout(new Set(found.songs.filter((song) => !song.fits).map((song) => song.path)));
        setWaiting(false);
      },
      (cause: Error) => {
        setAnswer(undefined);
        setProblem(cause.message);
        setWaiting(false);
      },
    );
  };

  const answers = new Map((answer?.songs ?? []).map((row) => [row.path, row]));
  const rows = songs.flatMap((song) => {
    const row = answers.get(song.path);
    return row ? [{ ...row, song, differs: row.tags ? disagreements(song, row.tags) : [] }] : [];
  });
  const use = rows.filter((row) => row.tags && !without.has(row.path));
  const differing = use.filter((row) => row.differs.length).length;
  const shared = (["album", "albumartist", "year"] as const).filter((name) =>
    rows.some((row) => row.differs.includes(name)),
  );
  const names = { album: "Album", albumartist: "Album artist", year: "Year" };

  return (
    <section className="compare" aria-label="Compare with MusicBrainz">
      <button type="button" className="link" onClick={onBack}>
        Back to the shelf <kbd>Esc</kbd>
      </button>
      <h2 className="t-head mt-3">
        What does MusicBrainz say about{" "}
        {songs.length === 1 ? `“${songs[0].tags.title}”` : `these ${songs.length} songs`}?
      </h2>
      <p className="quiet">
        Paste the link of a release for an album, or of a recording for one song. Nothing changes until you say so.{" "}
        <a className="link" href={searchLink(songs)} target="_blank" rel="noreferrer">
          Search MusicBrainz
        </a>
      </p>
      <form
        className="mt-4 flex gap-2"
        onSubmit={(event) => {
          event.preventDefault();
          compare();
        }}
      >
        <input
          ref={field}
          className="field"
          type="url"
          aria-label="MusicBrainz link"
          placeholder="https://musicbrainz.org/release/…"
          value={link}
          onChange={(event) => setLink(event.target.value)}
          onPaste={(event) => {
            const text = event.clipboardData.getData("text");
            if (!link && /musicbrainz\.org\/(release|recording)\//.test(text)) {
              event.preventDefault();
              setLink(text);
              compare(text);
            }
          }}
        />
        <button type="submit" className="btn" disabled={waiting || !link.trim()}>
          {waiting ? "Comparing…" : "Compare"}
        </button>
      </form>
      <p role="status" className={cn("quiet", slow && "mt-3")}>
        {slow && "MusicBrainz is taking its time. sleeve asks again by itself, with longer and longer breaks."}
      </p>
      {problem && (
        <div className="mt-4">
          <Note kind="bad" title={problem} />
        </div>
      )}

      {answer && (
        <div className="swap mt-6">
          <h3 className="t-sub">
            {answer.artist}, {answer.title}
            {answer.year && <span className="quiet"> ({answer.year})</span>}
          </h3>
          {shared.length > 0 && (
            <dl className="kv mt-3">
              {shared.map((name) => {
                const row = rows.find((item) => item.differs.includes(name));
                return (
                  <div key={name} className="contents">
                    <dt>{names[name]}</dt>
                    <dd className="diffv">
                      <s className="quiet">{(row && fieldOf(row.song, name)) || "empty"}</s> →{" "}
                      {row?.tags?.[name] || "empty"}
                    </dd>
                  </div>
                );
              })}
            </dl>
          )}
          <div className="table-wrap mt-4">
            <table className="compare-table">
              <thead>
                <tr>
                  <th scope="col">
                    <span className="sr">Use</span>
                  </th>
                  <th scope="col">Yours</th>
                  <th scope="col">MusicBrainz</th>
                  <th scope="col">Length</th>
                </tr>
              </thead>
              <tbody>
                {rows.map(({ song, tags, off, differs, fits, path }) => {
                  const named = differs.includes("title") || differs.includes("artist");
                  const placed = differs.includes("track") || differs.includes("disc");
                  const place = (of: Song["tags"]) =>
                    `${(of.disctotal ?? 0) > 1 ? `${of.disc}-` : ""}${of.track || ""}`;
                  return (
                    <tr key={path}>
                      <td>
                        <input
                          type="checkbox"
                          className="check"
                          aria-label={`Change ${song.tags.title}`}
                          disabled={!tags}
                          checked={Boolean(tags) && !without.has(path)}
                          onChange={() =>
                            setWithout((now) => {
                              const next = new Set(now);
                              if (!next.delete(path)) next.add(path);
                              return next;
                            })
                          }
                        />
                      </td>
                      <td>
                        <span className="num quiet">{place(song.tags)}</span> {song.tags.title}
                        {differs.includes("artist") && <span className="t-small quiet block">{song.tags.artist}</span>}
                      </td>
                      {tags ? (
                        <td className={cn((named || placed) && "diff")}>
                          <span className={cn("num", !placed && "quiet")}>{place(tags)}</span>{" "}
                          <span className={cn(!named && "quiet")}>{tags.title}</span>
                          {differs.includes("artist") && <span className="t-small block">{tags.artist}</span>}
                        </td>
                      ) : (
                        <td className="quiet">not on this release</td>
                      )}
                      <td className={cn("num t-small", tags && !fits ? "ask" : "quiet")}>
                        {clock(song.duration)}
                        {tags && Math.abs(off) >= 2 && (
                          <span className="block">
                            {off > 0 ? "+" : "−"}
                            {Math.abs(Math.round(off))} s there
                          </span>
                        )}
                        {tags && !fits && <span className="block">doesn't fit</span>}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
          {answer.missing.length > 0 && answer.kind === "release" && (
            <p className="t-small quiet mt-3">
              Also on the release, but not among your songs: {answer.missing.slice(0, 12).join(", ")}
              {answer.missing.length > 12 ? ` and ${answer.missing.length - 12} more` : ""}.
            </p>
          )}
          <div className="edit-acts">
            <button
              type="button"
              className="btn primary"
              disabled={!use.length || busy}
              onClick={() =>
                onUse(
                  asked,
                  use.map((row) => row.path),
                  answer,
                )
              }
            >
              {differing || !use.length
                ? `Use this for ${plural(use.length, "song")}`
                : `Everything agrees. Link ${plural(use.length, "song")} to it`}
            </button>
          </div>
        </div>
      )}
    </section>
  );
}
