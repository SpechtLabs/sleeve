"use client";

import Link from "next/link";
import { useState } from "react";
import { Cover, Empty, Modal, Note, PlayButton, Skeleton } from "@/components/parts";
import { send } from "@/lib/client";
import { baseName, plural, size, when } from "@/lib/format";
import { atticReason, splitTitle } from "@/lib/history";
import { useLive, useLoad } from "@/lib/live";
import type { AtticEntry } from "@/lib/types";

const pageSize = 60;

export function AtticView() {
  const { rev, reload, say } = useLive();
  const attic = useLoad<AtticEntry[] | null>("/api/attic", rev.library + rev.drop);
  const [asking, setAsking] = useState<AtticEntry[] | null>(null);
  const [problem, setProblem] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [all, setAll] = useState(false);

  const entries = attic.data ?? [];
  const total = entries.reduce((sum, entry) => sum + entry.size, 0);
  const done = () => {
    setBusy(false);
    setProblem(undefined);
    attic.reload();
    reload();
  };
  const failed = (cause: Error) => {
    setBusy(false);
    setProblem(cause.message);
  };

  const restore = (entry: AtticEntry) => {
    setBusy(true);
    send<{ path: string; where: string }[] | null>("POST", "/api/attic/restore", { paths: [entry.path] }).then(
      (back) => {
        const where = back?.[0]?.where;
        say(
          where === "inbox"
            ? `${entry.title || baseName(entry.path)} is in the inbox, because sleeve needs to know where it goes.`
            : `Put ${entry.title || baseName(entry.path)} back on the shelf.`,
          where !== "inbox",
        );
        done();
      },
      failed,
    );
  };

  const remove = () => {
    if (!asking) return;
    setBusy(true);
    send<{ freed: number }>("POST", "/api/attic/delete", { paths: asking.map((entry) => entry.path) }).then(
      (answer) => {
        say(
          `Deleted ${plural(asking.length, "copy", "copies")} for good${answer?.freed ? `, ${size(answer.freed)} freed` : ""}.`,
        );
        setAsking(null);
        done();
      },
      failed,
    );
  };

  if (attic.loading && !attic.data) return <Skeleton label="Looking into the attic" />;
  if (attic.data && !entries.length) {
    return (
      <Empty title="The attic is empty">
        <p className="lede">
          Copies that sleeve replaces, second copies and anything you discard are kept here until you delete them.
          sleeve never deletes audio by itself.
        </p>
      </Empty>
    );
  }

  const shown = all ? entries : entries.slice(0, pageSize);
  const askingBytes = (asking ?? []).reduce((sum, entry) => sum + entry.size, 0);

  return (
    <>
      <div className="page-head">
        <h1 className="t-page">The attic</h1>
        <div className="row">
          <p className="lede">
            {plural(entries.length, "copy", "copies")} that left your library, {size(total)}. They stay here until you
            delete them.
          </p>
          <button type="button" className="btn danger" onClick={() => setAsking(entries)}>
            Delete all for good…
          </button>
        </div>
      </div>
      {attic.error && <Note kind="bad" title={attic.error} />}
      {problem && !asking && <Note kind="bad" title={problem} />}

      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th scope="col">Copy</th>
              <th scope="col">Why it's here</th>
              <th scope="col">Size</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {shown.map((entry) => {
              const { who, what } = splitTitle(entry.title || baseName(entry.path));
              return (
                <tr key={entry.path}>
                  <td>
                    <span className="flex items-center gap-3">
                      {entry.why !== "cover" && (
                        <PlayButton
                          src={`/api/audio?attic=${encodeURIComponent(entry.path)}`}
                          what={entry.title || baseName(entry.path)}
                        />
                      )}
                      <Cover
                        className="w-9"
                        seed={entry.title || entry.path}
                        src={`/api/cover?attic=${encodeURIComponent(entry.path)}`}
                      />
                      <span className="min-w-0">
                        <b className="who-inline">{who || what}</b>
                        {who && <br />}
                        {who && what}
                        <span className="path block">{entry.was || entry.path}</span>
                      </span>
                    </span>
                  </td>
                  <td>
                    {atticReason(entry.why)}
                    <span className="t-small quiet block">{when(entry.created)}</span>
                  </td>
                  <td className="num">{size(entry.size)}</td>
                  <td className="act">
                    {entry.why === "cover" ? (
                      <Link className="link" href="/history">
                        History
                      </Link>
                    ) : (
                      <button type="button" className="link" disabled={busy} onClick={() => restore(entry)}>
                        Put back
                      </button>
                    )}
                    <button type="button" className="link" disabled={busy} onClick={() => setAsking([entry])}>
                      Delete
                    </button>
                  </td>
                </tr>
              );
            })}
            {!all && entries.length > pageSize && (
              <tr className="fold">
                <td colSpan={4}>
                  <button type="button" className="link" onClick={() => setAll(true)}>
                    {entries.length - pageSize} more. Show them
                  </button>
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>

      <Modal
        open={asking !== null}
        onClose={() => setAsking(null)}
        alert
        title={
          asking?.length === 1 ? "Delete this copy for good?" : `Delete all ${asking?.length ?? 0} copies for good?`
        }
      >
        <p>
          This frees {size(askingBytes)} and it's the one thing sleeve can't undo. Your library isn't touched.
          {(asking?.length ?? 0) > 1
            ? " Imports in History that put these copies here can't be taken back afterwards."
            : ""}
        </p>
        {problem && <Note kind="bad" title={problem} />}
        <div className="row">
          <button type="button" className="btn" onClick={() => setAsking(null)}>
            {asking?.length === 1 ? "Keep it" : "Keep them"}
          </button>
          <button type="button" className="btn danger primary" disabled={busy} onClick={remove}>
            {asking?.length === 1 ? "Delete this copy" : `Delete ${asking?.length ?? 0} copies`}
          </button>
        </div>
      </Modal>
    </>
  );
}
