"use client";

import { useState } from "react";
import { Half, Note, Spine } from "@/components/parts";
import { answerAll, type Progress } from "@/lib/answers";
import { plural } from "@/lib/format";
import { splitTitle } from "@/lib/history";
import { byDrop } from "@/lib/inbox";
import type { Drop, Question } from "@/lib/types";

interface PickProps {
  questions: Question[];
  drops: Map<number, Drop>;
  /** Audiobooks have a folder. */
  books?: boolean;
  /** The case that's open beside the list. */
  current?: string;
  onDone: (said: string) => void;
  onEnd: () => void;
}

const filesOf = (questions: Question[]) =>
  questions.reduce((sum, question) => sum + (question.body.files?.length ?? 0), 0);

/** The queue with ticks, to move several cases out at once. */
export function Pick({ questions, drops, books, current, onDone, onEnd }: PickProps) {
  const [ticked, setTicked] = useState<ReadonlySet<number>>(new Set());
  const [progress, setProgress] = useState<Progress>();
  const [problem, setProblem] = useState<string>();
  const chosen = questions.filter((question) => ticked.has(question.id));
  const files = filesOf(chosen);

  const tick = (list: Question[], on: boolean) =>
    setTicked((now) => {
      const next = new Set(now);
      for (const { id } of list) on ? next.add(id) : next.delete(id);
      return next;
    });

  const move = async (action: "discard" | "book") => {
    setProblem(undefined);
    const went = await answerAll(chosen, () => ({ action }), setProgress);
    if (went) setProblem(went);
    else onDone(`Moved ${plural(files, "file")} to ${action === "book" ? "your audiobooks" : "the attic"}`);
  };

  return (
    <>
      <div className="page-head mb-4">
        <h2 className="t-head">What doesn't belong here?</h2>
        <p className="t-small quiet">
          Tick film clips, sounds and the like{books ? ", or audiobooks" : ""}. History brings back whatever you move.
        </p>
      </div>
      {byDrop(questions).map(([drop, list]) => {
        const count = list.filter((question) => ticked.has(question.id)).length;
        const name = drops.get(drop)?.name ?? "An older drop";
        return (
          <section key={drop} className="ticks" aria-label={name}>
            <h3 className="ticks-drop">
              <Half
                all={count === list.length}
                some={count > 0}
                label={`Select all ${list.length} from ${name}`}
                onChange={() => tick(list, count < list.length)}
              />
              <span className="min-w-0 truncate">{name}</span>
              <span className="num quiet">{list.length}</span>
            </h3>
            {list.map((question) => {
              const { who, what } = splitTitle(question.title);
              const own = filesOf([question]);
              return (
                <div key={question.id} className="ticks-row">
                  <input
                    type="checkbox"
                    className="check"
                    aria-label={`Select ${question.title}`}
                    checked={ticked.has(question.id)}
                    onChange={(event) => tick([question], event.target.checked)}
                  />
                  <Spine
                    href={`/inbox?case=${question.id}`}
                    seed={question.title}
                    cover={question.body.files?.[0] ? `/api/cover?file=${question.body.files[0].id}` : undefined}
                    who={who || what}
                    what={who ? what : ""}
                    sub={own > 1 ? plural(own, "file") : undefined}
                    current={String(question.id) === current}
                  />
                </div>
              );
            })}
          </section>
        );
      })}
      <div className="ticks-bar">
        {problem && <Note kind="bad" title={problem} />}
        <button
          type="button"
          className="btn primary"
          disabled={!chosen.length || Boolean(progress)}
          onClick={() => move("discard")}
        >
          {progress
            ? `Moving ${progress.done + 1} of ${progress.total}…`
            : chosen.length
              ? `Move ${plural(files, "file")} to the attic`
              : "Move to the attic"}
        </button>
        {books && (
          <button
            type="button"
            className="link"
            disabled={!chosen.length || Boolean(progress)}
            onClick={() => move("book")}
          >
            To my audiobooks
          </button>
        )}
        <button type="button" className="link" disabled={Boolean(progress)} onClick={onEnd}>
          Cancel
        </button>
      </div>
    </>
  );
}
