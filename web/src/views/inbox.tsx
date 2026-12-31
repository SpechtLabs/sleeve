"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useEffect, useMemo, useRef, useState } from "react";
import { Empty, Note, Skeleton, Spine } from "@/components/parts";
import { inChord, typing } from "@/lib/chord";
import { send } from "@/lib/client";
import { plural } from "@/lib/format";
import { splitTitle } from "@/lib/history";
import { type Case, casesOf, findCase, headingOf } from "@/lib/inbox";
import { useLive, useLoad } from "@/lib/live";
import type { Rule } from "@/lib/types";
import { type CaseKeys, CaseView } from "@/views/cases";
import { Pick } from "@/views/pick";

function ask(item: Case): string {
  return item.group ? `Accept these ${item.questions.length} together?` : headingOf(item.questions[0]);
}

export function InboxView() {
  const router = useRouter();
  const key = useSearchParams().get("case");
  const { questions, questionsError, reloadQuestions, reload, state, say, rev } = useLive();
  const rules = useLoad<Rule[] | null>("/api/rules", rev.inbox);
  const keys = useRef<CaseKeys>({});
  const [picking, setPicking] = useState(false);
  const [asking, setAsking] = useState(false);

  const cases = useMemo(() => casesOf(questions ?? []), [questions]);
  const current = useMemo(() => findCase(cases, questions ?? [], key), [cases, questions, key]);
  const drops = new Map((state?.drops ?? []).map((drop) => [drop.id, drop]));
  const index = current ? cases.findIndex((item) => item.key === current.key) : -1;

  const go = (item: Case | undefined) => router.replace(item ? `/inbox?case=${item.key}` : "/inbox", { scroll: false });

  const done = (said: string) => {
    say(said, true);
    // The next one in line, or the one before if this was the last.
    const next = cases[index + 1] ?? cases[index - 1];
    go(next && next.key !== current?.key ? next : undefined);
    reloadQuestions();
    reload();
  };

  const again = async () => {
    setAsking(true);
    try {
      const { files } = await send<{ files: number }>("POST", "/api/inbox/again");
      say(files ? `Checking ${plural(files, "file")} again. What's still unclear comes back here` : "Nothing to check");
      go(undefined);
      reloadQuestions();
      reload();
    } catch (cause) {
      say(cause instanceof Error ? cause.message : "That didn't work");
    }
    setAsking(false);
  };

  useEffect(() => {
    const down = (event: KeyboardEvent) => {
      if (
        event.metaKey ||
        event.ctrlKey ||
        event.altKey ||
        inChord() ||
        typing(event.target) ||
        document.querySelector("[role=dialog],[role=alertdialog]")
      )
        return;
      const onControl = event.target instanceof HTMLButtonElement || event.target instanceof HTMLAnchorElement;
      const pressed = event.key.toLowerCase();
      if (pressed === "s") setPicking(!picking);
      else if (pressed === "escape" && picking) setPicking(false);
      else if (picking) return;
      else if (pressed === "j" && cases[index + 1]) go(cases[index + 1]);
      else if (pressed === "k" && index > 0) go(cases[index - 1]);
      else if (["1", "2", "3"].includes(pressed)) keys.current.pick?.(Number(pressed) - 1);
      else if (pressed === "enter" && !onControl) keys.current.primary?.();
      else if (pressed === "l") keys.current.link?.();
      else if (pressed === "t") keys.current.tags?.();
      else if (pressed === "b") keys.current.book?.();
      else if (pressed === "x") keys.current.discard?.();
      else return;
      event.preventDefault();
    };
    window.addEventListener("keydown", down);
    return () => window.removeEventListener("keydown", down);
  });

  if (!questions && questionsError) return <Note kind="bad" title={questionsError} />;
  if (!questions) return <Skeleton label="Looking into the inbox" />;

  const busy = (state?.drops ?? []).filter((drop) => drop.state === "waiting" || drop.state === "working").length;
  if (!cases.length && busy) {
    return (
      <Empty title="Nothing is waiting for you yet">
        <p className="lede">
          sleeve is still checking {plural(busy, "drop")}. What it can't settle on its own comes here.
        </p>
        <p>
          <Link className="btn" href="/">
            Watch it work
          </Link>
        </p>
      </Empty>
    );
  }

  if (!cases.length) {
    return (
      <Empty title="Nothing is waiting for you">
        <p className="lede">
          sleeve only asks when the evidence disagrees. Everything dropped so far went through on its own or has been
          decided.
        </p>
        <p className="flex flex-wrap items-center gap-4">
          <Link className="btn" href="/history">
            See what it did
          </Link>
          {(rules.data?.length ?? 0) > 0 && (
            <Link className="link" href="/inbox/rules">
              {plural(rules.data?.length ?? 0, "rule")} answering for you
            </Link>
          )}
        </p>
      </Empty>
    );
  }

  // On a phone the queue is its own screen, so a case only opens when asked for.
  const hasCase = Boolean(key && current);
  return (
    <div className={hasCase ? "inbox has-case" : "inbox"}>
      <div className="queue-col">
        {picking ? (
          <Pick
            questions={questions}
            drops={drops}
            books={state?.books}
            current={key ?? undefined}
            onEnd={() => setPicking(false)}
            onDone={(said) => {
              setPicking(false);
              done(said);
            }}
          />
        ) : (
          <>
            <div className="page-head mb-4">
              <h2 className="t-head">{cases.length} waiting for you</h2>
              <p className="t-small quiet">
                Oldest first. <kbd>J</kbd> <kbd>K</kbd> to move.{" "}
                {(rules.data?.length ?? 0) > 0 ? (
                  <>
                    <Link className="link" href="/inbox/rules">
                      {plural(rules.data?.length ?? 0, "rule")}
                    </Link>{" "}
                    {rules.data?.length === 1 ? "is" : "are"} answering for you.
                  </>
                ) : null}
              </p>
              <p className="queue-tools t-small">
                <button type="button" className="link" onClick={() => setPicking(true)}>
                  Select several <kbd>S</kbd>
                </button>
                <button
                  type="button"
                  className="link"
                  disabled={asking}
                  onClick={again}
                  title="Look everything up once more, for example after an update"
                >
                  Check all again
                </button>
              </p>
            </div>
            <nav className="queue" aria-label="Waiting for you">
              {cases.map((item) => {
                const first = item.questions[0];
                const { who, what } = splitTitle(first.title);
                const drop = drops.get(item.drop);
                return (
                  <Spine
                    key={item.key}
                    href={`/inbox?case=${item.key}`}
                    seed={first.title}
                    cover={first.body.files?.[0] ? `/api/cover?file=${first.body.files[0].id}` : undefined}
                    who={item.group ? (drop?.name ?? "One drop") : who || what}
                    what={item.group ? `${plural(item.questions.length, "file")} with a suggestion` : who ? what : ""}
                    sub={ask(item)}
                    ask
                    current={item.key === current?.key}
                  />
                );
              })}
            </nav>
          </>
        )}
      </div>
      <article className="case" aria-live="polite">
        <Link className="link back" href="/inbox" scroll={false}>
          Back to the {cases.length} waiting
        </Link>
        {current ? (
          <div key={current.key} className="case swap">
            <CaseView
              key={current.key}
              item={current}
              questions={questions}
              drop={drops.get(current.drop)}
              keys={keys}
              onDone={done}
            />
          </div>
        ) : (
          key && (
            <Note title="This one no longer needs you.">
              A rule or a later drop settled it.{" "}
              <Link className="link" href="/inbox">
                Next case
              </Link>
            </Note>
          )
        )}
      </article>
    </div>
  );
}
