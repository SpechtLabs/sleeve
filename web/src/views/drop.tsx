"use client";

import Link from "next/link";
import { useState } from "react";
import { CountLine, Note, PlayButton, Skeleton, Spine, Steps } from "@/components/parts";
import { send } from "@/lib/client";
import { countOf, isPaused } from "@/lib/count";
import { clock, dayName, duration, plural, quality, size, timeOfDay } from "@/lib/format";
import { foundName, foundWhere } from "@/lib/found";
import { type Upload, useLive } from "@/lib/live";
import type { Drop, Found } from "@/lib/types";

function SleeveArt() {
  return (
    <div className="sleeve-art" aria-hidden="true">
      <svg viewBox="0 0 200 200" aria-hidden="true">
        <g className="disc">
          <circle cx="150" cy="100" r="78" className="fill-ink" />
          <circle cx="150" cy="100" r="26" className="fill-well" />
          <circle cx="150" cy="100" r="5" className="fill-paper" />
        </g>
        <rect x="4" y="12" width="160" height="176" strokeWidth="3" className="fill-paper stroke-ink" />
        <circle cx="84" cy="100" r="30" className="fill-ink" />
        <circle cx="84" cy="100" r="9" className="fill-well" />
      </svg>
    </div>
  );
}

function useAct(reload: () => void) {
  const [problem, setProblem] = useState<string>();
  const [busy, setBusy] = useState(false);
  const act = (path: string) => {
    setBusy(true);
    send("POST", path).then(
      () => {
        setProblem(undefined);
        setBusy(false);
        reload();
      },
      (cause: Error) => {
        setProblem(cause.message);
        setBusy(false);
      },
    );
  };
  return { act, problem, busy };
}

function UploadRow({ upload }: { upload: Upload }) {
  const { retryUpload, dismissUpload, reload } = useLive();
  const giveUp = () => {
    if (upload.drop) send("POST", `/api/drops/${upload.drop}/attic`).then(reload, reload);
    dismissUpload(upload.key);
  };
  const left = upload.files - upload.sentFiles;
  return (
    <li className="job">
      <div className="job-head">
        <h3 className="t-sub">{upload.name}</h3>
        <span className="t-small quiet">
          {upload.state === "sending"
            ? "sending now"
            : `upload stopped at ${upload.sentFiles} of ${plural(upload.files, "file")}`}
        </span>
      </div>
      {upload.state === "broken" ? (
        <Note
          kind="bad"
          title="The upload broke off."
          actions={
            <>
              <button type="button" className="btn" onClick={() => retryUpload(upload.key)}>
                Send the missing {plural(left, "file")}
              </button>
              <button type="button" className="btn" onClick={giveUp}>
                Give up on this drop
              </button>
            </>
          }
        >
          {upload.error}{" "}
          {upload.sentFiles > 0
            ? `The ${plural(upload.sentFiles, "file")} that arrived ${upload.sentFiles === 1 ? "is" : "are"} kept.`
            : ""}
        </Note>
      ) : (
        <>
          <Steps now="receive" />
          <div className="meter" aria-hidden="true">
            <span style={{ width: `${upload.bytes ? (upload.sentBytes / upload.bytes) * 100 : 0}%` }} />
          </div>
          <p className="t-small quiet num">
            Sent {upload.sentFiles} of {plural(upload.files, "file")}, {size(upload.sentBytes)} of {size(upload.bytes)}.
            Keep this page open until the upload is through.
          </p>
        </>
      )}
    </li>
  );
}

function head(drop: Drop): string {
  const parts = [
    `dropped ${dayName(drop.created) === "Today" ? "" : `${dayName(drop.created).toLowerCase()}, `}${timeOfDay(drop.created)}`,
  ];
  if (drop.origin && drop.origin !== "browser") parts.push(`from the ${drop.origin}`);
  if (drop.state === "done" && drop.finished) parts.push(`done in ${duration(drop.finished - drop.created)}`);
  if (drop.state === "canceled") parts.push("given up");
  return parts.join(", ");
}

/** What the files turned out to be. The name of a file says little, so this is the answer people look for. */
function FoundList({ found, more, drop }: { found: Found[]; more: number; drop: number }) {
  if (!found.length) return null;
  return (
    <div className="found">
      {found.map((item) => {
        const { who, what, seed } = foundName(item);
        return (
          <Spine
            key={`${item.state} ${item.path ?? item.dir ?? item.question}`}
            href={item.question ? `/inbox?case=${item.question}` : undefined}
            seed={seed}
            cover={item.dir ? `/api/cover?dir=${encodeURIComponent(item.dir)}` : undefined}
            who={who}
            what={what}
            sub={foundWhere(item)}
            ask={item.state === "asked"}
            meta={
              item.path &&
              item.file && (
                <span className="found-meta">
                  <span>
                    {quality(item.file)}
                    <br />
                    {clock(item.file.duration)}
                  </span>
                  <PlayButton src={`/api/audio?track=${encodeURIComponent(item.path)}`} what={what || who} />
                </span>
              )
            }
          />
        );
      })}
      {more > 0 && (
        <p className="t-small quiet pt-2">
          And {more} more.{" "}
          <Link className="link" href={`/history?drop=${drop}`}>
            See all in History
          </Link>
        </p>
      )}
    </div>
  );
}

function DropRow({ drop }: { drop: Drop }) {
  const { steps, reload } = useLive();
  const { act, problem, busy } = useAct(reload);
  const count = countOf(drop);
  const step = steps.get(drop.id) ?? drop.step;

  return (
    <li className="job">
      <div className="job-head">
        <h3 className="t-sub">{drop.name}</h3>
        <span className="t-small quiet">{head(drop)}</span>
      </div>
      {drop.state === "done" && <FoundList found={drop.found ?? []} more={drop.foundMore ?? 0} drop={drop.id} />}

      {drop.state === "failed" && (
        <Note
          kind="bad"
          title={drop.message || "sleeve stopped working on this drop."}
          actions={
            <>
              <button type="button" className="btn" disabled={busy} onClick={() => act(`/api/drops/${drop.id}/retry`)}>
                Try again
              </button>
              <button type="button" className="btn" disabled={busy} onClick={() => act(`/api/drops/${drop.id}/attic`)}>
                Move the files to the attic
              </button>
            </>
          }
        >
          Your library is unchanged and the files are safe in incoming.
        </Note>
      )}

      {drop.state === "receiving" && (
        <Note
          kind="bad"
          title="This upload didn't finish."
          actions={
            <button type="button" className="btn" disabled={busy} onClick={() => act(`/api/drops/${drop.id}/attic`)}>
              Give up on this drop
            </button>
          }
        >
          The files that arrived are kept. Drop the same folder again and sleeve sends only what's missing.
        </Note>
      )}

      {drop.state === "working" && <Steps now={step?.step ?? "check"} />}
      <CountLine count={count} />

      {isPaused(drop) && <Note title="Paused. sleeve carries on by itself.">{drop.message}</Note>}
      {drop.state === "waiting" && !drop.message && (
        <p className="t-small quiet">Waiting for its turn. sleeve works on one drop at a time.</p>
      )}
      {drop.state === "working" && step && (step.message || step.total > 0) && (
        <p className="t-small quiet num">
          {step.message}
          {step.message && step.total > 0 ? ", " : ""}
          {step.total > 0 ? `${step.done} of ${step.total}` : ""}
        </p>
      )}
      {drop.state !== "done" && <FoundList found={drop.found ?? []} more={drop.foundMore ?? 0} drop={drop.id} />}
      {count.others && <p className="t-small quiet">{count.others}</p>}
      {drop.state === "done" && count.total === 0 && !count.others && (
        <p className="t-small quiet">Nothing in this drop was audio.</p>
      )}
      {drop.state === "done" &&
        (count.terms.some((term) => term.key === "shelved") || count.terms.some((term) => term.key === "attic")) && (
          <p className="t-small">
            <Link className="link" href={`/history?drop=${drop.id}`}>
              See what happened to each file
            </Link>
          </p>
        )}
      {problem && <Note kind="bad" title={problem} />}
    </li>
  );
}

export function DropView() {
  const { state, error, uploads, chooseFiles } = useLive();
  const mine = new Set(uploads.map((upload) => upload.drop));
  const drops = (state?.drops ?? []).filter((drop) => !mine.has(drop.id));
  const open = drops.filter((drop) => drop.state !== "done" && drop.state !== "canceled");
  const closed = drops.filter((drop) => drop.state === "done" || drop.state === "canceled");
  const today = closed.filter((drop) => dayName(drop.finished || drop.created) === "Today");
  const shown = today.length ? today : closed.slice(0, 5);
  const nothing = state && !uploads.length && !drops.length;

  return (
    <>
      <div className="dropzone">
        <SleeveArt />
        <div>
          <h1 className="t-page">Drop music here, then walk away</h1>
          <p className="lede mt-3">
            An album folder, a single file or a whole pile of them. sleeve works out which it is, and only asks when it
            isn't sure.
          </p>
          <div className="actions">
            <button type="button" className="btn primary only-wide" onClick={() => chooseFiles(true)}>
              Choose a folder
            </button>
            <button type="button" className="btn primary only-phone" onClick={() => chooseFiles(false)}>
              Choose files
            </button>
            <button type="button" className="btn only-wide" onClick={() => chooseFiles(false)}>
              Choose files
            </button>
            <button type="button" className="btn only-phone" onClick={() => chooseFiles(true)}>
              Choose a folder
            </button>
          </div>
          <p className="t-small quiet mt-3">
            You can drop anywhere on this page. Nothing reaches your library until it's checked twice.
          </p>
        </div>
      </div>

      {!state && !error && <Skeleton label="Asking sleeve what it's doing" />}
      {!state && error && <Note kind="bad" title={error} />}

      {nothing && (
        <section>
          <div className="sec-head">
            <h2 className="t-head">Nothing running</h2>
          </div>
          <div className="empty">
            <p>Drops show up here with a count of every file, so you can see where each one went.</p>
            {state.watched && (
              <p className="quiet">
                Rip software can also write into the watched folder <span className="path">{state.watched}</span>.
                sleeve picks a folder up once it has been still for a minute.
              </p>
            )}
          </div>
        </section>
      )}

      {(uploads.length > 0 || open.length > 0) && (
        <section aria-live="polite">
          <div className="sec-head">
            <h2 className="t-head">Working now</h2>
            <span className="t-small quiet">
              {uploads.some((upload) => upload.state === "sending")
                ? "Uploads need this page. The rest carries on without it."
                : "You can close this page. The work carries on."}
            </span>
          </div>
          <ul>
            {uploads.map((upload) => (
              <UploadRow key={upload.key} upload={upload} />
            ))}
            {open.map((drop) => (
              <DropRow key={drop.id} drop={drop} />
            ))}
          </ul>
        </section>
      )}

      {shown.length > 0 && (
        <section>
          <div className="sec-head">
            <h2 className="t-head">{today.length ? "Finished today" : "Finished earlier"}</h2>
            <Link className="link t-small" href="/history">
              All history
            </Link>
          </div>
          <ul>
            {shown.map((drop) => (
              <DropRow key={drop.id} drop={drop} />
            ))}
          </ul>
        </section>
      )}
    </>
  );
}
