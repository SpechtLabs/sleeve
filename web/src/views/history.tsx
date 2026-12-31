"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useEffect, useMemo, useState } from "react";
import { CountLine, Cover, Empty, Note, Skeleton, Spine, tick } from "@/components/parts";
import { request, send, withParams } from "@/lib/client";
import { countOf } from "@/lib/count";
import { plural, size, timeOfDay, when } from "@/lib/format";
import { byDay, meta, sharingLine, splitTitle, summary, undoEffect } from "@/lib/history";
import { useLive, useLoad } from "@/lib/live";
import type { Change } from "@/lib/types";

function Evidence({ change, onChanged }: { change: Change; onChanged: () => void }) {
  const { reload, say } = useLive();
  const [problem, setProblem] = useState<string>();
  const [busy, setBusy] = useState(false);
  const { who, what } = splitTitle(change.title);
  const added = change.added ?? [];
  const sharing = sharingLine(change);
  const bytes = added.reduce((sum, track) => sum + (track.file.size ?? 0), 0);

  const undo = () => {
    setBusy(true);
    send("POST", `/api/history/${change.id}/undo`).then(
      () => {
        setBusy(false);
        setProblem(undefined);
        say(`Took back: ${change.title}`);
        onChanged();
        reload();
      },
      (cause: Error) => {
        setBusy(false);
        setProblem(cause.message);
      },
    );
  };

  return (
    <div className="evidence">
      <Cover
        seed={change.title}
        src={change.dir && !change.books ? `/api/cover?dir=${encodeURIComponent(change.dir)}` : undefined}
      />
      <div className="liner">
        <h3 className="t-head">{who ? `${who}, ${what}` : what}</h3>
        <ul className="liner">
          {(change.evidence ?? []).map((sentence) => (
            <li key={sentence}>
              {tick}
              <span>{sentence}</span>
            </li>
          ))}
          {(change.books ?? 0) > 0 && (
            <li>
              {tick}
              <span>
                <b>In your audiobooks.</b> <span className="path">{change.dir}/</span>{" "}
                {plural(change.books ?? 0, "file")}, with their names and tags as they came.
              </span>
            </li>
          )}
          {added.length > 0 && (
            <li>
              {tick}
              <span>
                <b>On the shelf.</b> <span className="path">{change.dir}/</span>{" "}
                {added.length === 1 ? "1 file" : `${added.length} files`}
                {bytes ? `, ${size(bytes)}` : ""}.
              </span>
            </li>
          )}
          {(change.removed?.length ?? 0) > 0 && (
            <li className="hm">
              <svg viewBox="0 0 14 14" aria-hidden="true">
                <circle cx="7" cy="7" r="5.5" fill="none" stroke="currentColor" strokeWidth="2" />
              </svg>
              <span>
                <b>
                  Took {change.removed?.length === 1 ? "1 track" : `${change.removed?.length} tracks`} off the shelf.
                </b>{" "}
                They're in the{" "}
                <Link className="link" href="/attic">
                  attic
                </Link>
                .
              </span>
            </li>
          )}
          {sharing && (
            <li>
              {tick}
              <span>
                <b>{sharing.title}</b> {sharing.text}
              </span>
            </li>
          )}
          {!change.evidence?.length && !added.length && (
            <li className="plain">
              <span className="quiet">{summary(change)}</span>
            </li>
          )}
        </ul>

        {change.undone ? (
          <Note title={`Taken back ${when(change.undone)}.`}>
            Everything this change did was put back the way it was.
          </Note>
        ) : change.kind === "undo" ? (
          <p className="t-small quiet">
            This is the record of something you took back. It can't be taken back itself; drop the music again instead.
          </p>
        ) : (
          <div className="flex flex-wrap items-center gap-3">
            <button type="button" className="btn" disabled={busy} onClick={undo}>
              Undo this
            </button>
            <span className="t-small quiet">{undoEffect(change)}</span>
          </div>
        )}
        {problem && (
          <Note kind="bad" title="This can't be undone any more.">
            {problem}
          </Note>
        )}
      </div>
    </div>
  );
}

export function HistoryView() {
  const params = useSearchParams();
  const open = params.get("entry");
  const onlyDrop = params.get("drop");
  const { state, rev } = useLive();
  const [typed, setTyped] = useState("");
  const [query, setQuery] = useState("");
  const [older, setOlder] = useState<Change[]>([]);
  const [end, setEnd] = useState(false);
  const [more, setMore] = useState<string>();

  useEffect(() => {
    const timer = setTimeout(() => setQuery(typed.trim()), 250);
    return () => clearTimeout(timer);
  }, [typed]);

  const path = withParams("/api/history", { q: query });
  const first = useLoad<Change[] | null>(path, rev.library + rev.drop);
  // Older pages belong to one search.
  // biome-ignore lint/correctness/useExhaustiveDependencies: the path is the trigger.
  useEffect(() => {
    setOlder([]);
    setEnd(false);
  }, [path]);

  const changes = useMemo(() => {
    const seen = new Set<number>();
    return [...(first.data ?? []), ...older].filter((change) => {
      if (seen.has(change.id) || (onlyDrop && String(change.drop) !== onlyDrop)) return false;
      seen.add(change.id);
      return true;
    });
  }, [first.data, older, onlyDrop]);

  const loadOlder = () => {
    const last = [...(first.data ?? []), ...older].at(-1);
    if (!last) return;
    request<Change[] | null>(withParams("/api/history", { q: query, before: last.id })).then(
      (page) => {
        setMore(undefined);
        setOlder((now) => [...now, ...(page ?? [])]);
        if (!page?.length) setEnd(true);
      },
      (cause: Error) => setMore(cause.message),
    );
  };

  const drops = new Map((state?.drops ?? []).map((drop) => [drop.id, drop]));
  const days = byDay(changes);
  const filtered = Boolean(query || onlyDrop);

  if (first.data && !changes.length && !filtered) {
    return (
      <Empty title="Nothing has happened yet">
        <p className="lede">Every import, decision and undo is listed here with the evidence behind it.</p>
        <p>
          <Link className="btn primary" href="/">
            Drop some music
          </Link>
        </p>
      </Empty>
    );
  }

  return (
    <>
      <div className="page-head">
        <h1 className="t-page">What sleeve did, and why</h1>
        <div className="row">
          <p className="lede">Every entry opens to its evidence. Anything here can be taken back.</p>
          <input
            className="field max-w-[260px]"
            type="search"
            placeholder="Find an artist or album"
            aria-label="Find in history"
            value={typed}
            onChange={(event) => setTyped(event.target.value)}
          />
        </div>
        {onlyDrop && (
          <p className="t-small">
            Only the drop “{drops.get(Number(onlyDrop))?.name ?? onlyDrop}”.{" "}
            <Link className="link" href="/history">
              Show everything
            </Link>
          </p>
        )}
      </div>

      {first.error && <Note kind="bad" title={first.error} />}
      {first.loading && !first.data && <Skeleton label="Reading the history" />}
      {first.data && !changes.length && filtered && (
        <div className="empty">
          <p>Nothing in the history matches{query ? ` “${query}”` : " this drop"}.</p>
        </div>
      )}

      {days.map((day) => (
        <section key={day.name}>
          <div className="sec-head">
            <h2 className="t-head">{day.name}</h2>
          </div>
          {day.drops.map(({ drop: id, changes: list }) => {
            const drop = drops.get(id);
            return (
              <div key={id}>
                {drop && (
                  <div className="job">
                    <div className="job-head">
                      <h3 className="t-sub">{drop.name}</h3>
                      <span className="t-small quiet">
                        dropped {timeOfDay(drop.created)}
                        {drop.state === "working" ? ", still working" : ""}
                      </span>
                    </div>
                    <CountLine count={countOf(drop)} />
                  </div>
                )}
                {list.map((change) => {
                  const { who, what } = splitTitle(change.title);
                  const isOpen = open === String(change.id);
                  const you = change.kind === "undo";
                  return (
                    <div key={change.id} id={`entry-${change.id}`}>
                      <Spine
                        href={
                          isOpen
                            ? withParams("/history", { drop: onlyDrop ?? undefined })
                            : withParams("/history", { drop: onlyDrop ?? undefined, entry: change.id })
                        }
                        seed={change.title}
                        cover={change.dir ? `/api/cover?dir=${encodeURIComponent(change.dir)}` : undefined}
                        who={you ? "You" : who || what}
                        what={you ? `Took back ${change.title}` : who ? what : ""}
                        sub={change.undone ? `Taken back ${when(change.undone)}.` : summary(change)}
                        meta={
                          <>
                            {meta(change)}
                            <br />
                            {timeOfDay(change.created)}
                          </>
                        }
                        current={isOpen}
                        struck={Boolean(change.undone)}
                      />
                      {isOpen && <Evidence change={change} onChanged={first.reload} />}
                    </div>
                  );
                })}
              </div>
            );
          })}
        </section>
      ))}

      {changes.length >= 100 && !end && !onlyDrop && (
        <p className="pt-6">
          <button type="button" className="btn" onClick={loadOlder}>
            Show older entries
          </button>
        </p>
      )}
      {more && <Note kind="bad" title={more} />}
    </>
  );
}
