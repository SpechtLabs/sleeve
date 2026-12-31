"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { type ReactNode, useEffect, useRef, useState } from "react";
import { Modal, PlayerProvider } from "@/components/parts";
import { endChord, inChord, startChord, typing } from "@/lib/chord";
import { send, signOut } from "@/lib/client";
import { plural, size, when } from "@/lib/format";
import { casesOf } from "@/lib/inbox";
import { LiveProvider, useLive } from "@/lib/live";
import { isDark, toggleTheme } from "@/lib/theme";
import type { Change } from "@/lib/types";
import { fromDrop } from "@/lib/upload";

const pages = [
  { href: "/", label: "Drop", key: "d" },
  { href: "/inbox", label: "Inbox", key: "i" },
  { href: "/library", label: "Library", key: "l" },
  { href: "/gaps", label: "Gaps", key: "p" },
  { href: "/history", label: "History", key: "h" },
  { href: "/attic", label: "Attic", key: "a" },
] as const;

/** What the last change was, in the words of the rail. */
export function lastSentence(change: Change): string {
  const verbs: Record<Change["kind"], string> = {
    added: "Shelved",
    replaced: "Replaced a copy of",
    filled: "Filled gaps in",
    aside: "Set aside",
    restored: "Put back",
    undo: "Took back",
    edited: "Changed",
    ids: "Gave an ID to",
    book: "Moved to your audiobooks:",
  };
  return `${verbs[change.kind] ?? "Changed"} ${change.title}`;
}

function isCurrent(path: string, href: string): boolean {
  return href === "/" ? path === "/" : path === href || path.startsWith(`${href}/`);
}

function Wordmark() {
  return (
    <Link className="wordmark" href="/">
      <svg viewBox="0 0 22 22" aria-hidden="true">
        <rect x="1.5" y="1.5" width="19" height="19" fill="none" stroke="currentColor" strokeWidth="3" />
        <circle cx="11" cy="11" r="3.5" fill="currentColor" />
      </svg>
      sleeve
    </Link>
  );
}

function useCounts() {
  const { state, uploads, questions } = useLive();
  const running =
    uploads.filter((upload) => upload.state === "sending").length +
    (state?.drops ?? []).filter((drop) => drop.state === "working" || (drop.state === "waiting" && !drop.message))
      .length;
  const waiting = questions ? casesOf(questions).length : (state?.inbox ?? 0);
  return {
    running,
    waiting,
    side: {
      "/": running ? `${running} running` : "",
      "/inbox": "",
      "/library": state?.songs ? state.songs.toLocaleString("en") : "",
      "/history": "",
      "/attic": state?.atticBytes ? size(state.atticBytes) : "",
      "/gaps": state?.gaps ? String(state.gaps) : "",
    } as Record<string, string>,
  };
}

function Links() {
  const path = usePathname();
  const { waiting, side } = useCounts();
  return pages.map(({ href, label }) => (
    <Link key={href} href={href} aria-current={isCurrent(path, href) ? "page" : undefined}>
      {label}
      {href === "/inbox" && waiting > 0 ? (
        <span className="dot">
          {waiting}
          <span className="sr"> waiting</span>
        </span>
      ) : (
        <span className="n">{side[href]}</span>
      )}
    </Link>
  ));
}

function useUndoLast() {
  const { state, reload, say } = useLive();
  const [problem, setProblem] = useState<string>();
  const last = state?.last;
  const can = Boolean(last && last.kind !== "undo" && !last.undone);
  const undo = () => {
    if (!last || !can) return;
    send("POST", `/api/history/${last.id}/undo`).then(
      () => {
        setProblem(undefined);
        say(`Took back: ${last.title}`);
        reload();
      },
      (cause: Error) => setProblem(cause.message),
    );
  };
  return { last, can, undo, problem };
}

const libraryRows: [string[], string][] = [
  [["↑", "↓"], "Next and previous song. With Shift, select more"],
  [["Space"], "Select the song, or not"],
  [["⌘", "A"], "Select everything that's shown"],
  [["↵"], "Edit what's selected"],
  [["M"], "Move to another album"],
  [["P"], "Pick up, to put down elsewhere"],
  [["L"], "Compare with a MusicBrainz link"],
  [["/"], "Search"],
  [["Esc"], "One step back"],
  [["Z"], "Undo the last thing done"],
];

const keyRows: [string[], string][] = [
  [["G", "D", "I", "L", "P", "H", "A"], "Go to Drop, Inbox, Library, Gaps, History, Attic"],
  [["J", "K"], "Next and previous item"],
  [["1", "2", "3"], "Pick a candidate"],
  [["↵"], "Do the main action"],
  [["L"], "Paste a MusicBrainz link"],
  [["T"], "Keep my tags"],
  [["B"], "Move to your audiobooks"],
  [["X"], "Move to the attic"],
  [["S"], "Select several cases"],
  [["Space"], "Play 20 seconds of the file"],
  [["Z"], "Undo the last thing done"],
  [["O"], "Choose files to drop"],
];

function Keys({ open, onClose }: { open: boolean; onClose: () => void }) {
  const inLibrary = usePathname().startsWith("/library");
  const rows = inLibrary ? [keyRows[0], ...libraryRows] : keyRows;
  return (
    <Modal open={open} onClose={onClose} title="Keys">
      <dl className="keys">
        {rows.map(([keys, does]) => (
          <div key={does} className="contents">
            <dt className="flex flex-wrap items-center gap-1">
              {keys.map((key, index) => (
                <span key={key} className="contents">
                  <kbd>{key}</kbd>
                  {keys[0] === "G" && index === 0 && <span>then</span>}
                </span>
              ))}
            </dt>
            <dd>{does}</dd>
          </div>
        ))}
      </dl>
      <div className="row">
        <button type="button" className="btn primary" onClick={onClose}>
          Close
        </button>
      </div>
    </Modal>
  );
}

function Frame({ children }: { children: ReactNode }) {
  const path = usePathname();
  const router = useRouter();
  const { state, error, offline, signedOut, reload, startUpload, chooseFiles, note, say, uploads } = useLive();
  const { running } = useCounts();
  const { last, can, undo, problem } = useUndoLast();
  const [keys, setKeys] = useState(false);
  const [dark, setDark] = useState(false);
  const [over, setOver] = useState(false);
  const depth = useRef(0);
  const main = useRef<HTMLElement>(null);

  useEffect(() => setDark(isDark()), []);

  // A new page starts at its top, and the keyboard continues inside it.
  // biome-ignore lint/correctness/useExhaustiveDependencies: the path is the trigger.
  useEffect(() => {
    main.current?.focus({ preventScroll: true });
  }, [path]);

  // Dropping works on every page.
  useEffect(() => {
    const files = (event: DragEvent) => Array.from(event.dataTransfer?.types ?? []).includes("Files");
    const enter = (event: DragEvent) => {
      if (!files(event)) return;
      event.preventDefault();
      depth.current += 1;
      setOver(true);
    };
    const move = (event: DragEvent) => {
      if (files(event)) event.preventDefault();
    };
    const leave = (event: DragEvent) => {
      if (!files(event)) return;
      depth.current = Math.max(0, depth.current - 1);
      if (!depth.current) setOver(false);
    };
    const drop = (event: DragEvent) => {
      if (!files(event) || !event.dataTransfer) return;
      event.preventDefault();
      depth.current = 0;
      setOver(false);
      fromDrop(event.dataTransfer).then(
        (picked) => {
          startUpload(picked);
          router.push("/");
        },
        () => say("The browser wouldn't hand over those files. Use Choose files instead."),
      );
    };
    window.addEventListener("dragenter", enter);
    window.addEventListener("dragover", move);
    window.addEventListener("dragleave", leave);
    window.addEventListener("drop", drop);
    return () => {
      window.removeEventListener("dragenter", enter);
      window.removeEventListener("dragover", move);
      window.removeEventListener("dragleave", leave);
      window.removeEventListener("drop", drop);
    };
  }, [router, startUpload, say]);

  // Keys that work on every page. The inbox adds its own.
  useEffect(() => {
    const down = (event: KeyboardEvent) => {
      if (
        event.metaKey ||
        event.ctrlKey ||
        event.altKey ||
        typing(event.target) ||
        document.querySelector("[role=dialog],[role=alertdialog]")
      )
        return;
      const key = event.key.toLowerCase();
      if (inChord()) {
        endChord();
        const page = pages.find((item) => item.key === key);
        if (page) {
          event.preventDefault();
          router.push(page.href);
          return;
        }
      }
      if (key === "g") startChord();
      else if (event.key === "?") setKeys(true);
      else if (key === "z") undo();
      else if (key === "o") chooseFiles(false);
      else if (
        event.key === " " &&
        !(event.target instanceof HTMLButtonElement) &&
        !(event.target instanceof HTMLInputElement) &&
        !(event.target instanceof HTMLAnchorElement)
      ) {
        const scope = document.activeElement?.closest("tr, li, article") ?? document;
        const play =
          scope.querySelector<HTMLButtonElement>("[data-play]") ??
          document.querySelector<HTMLButtonElement>("[data-play]");
        if (play) {
          event.preventDefault();
          play.click();
        }
      }
    };
    window.addEventListener("keydown", down);
    return () => window.removeEventListener("keydown", down);
  });

  const connection = signedOut
    ? "Signed out"
    : offline
      ? "No connection to sleeve"
      : error && !state
        ? "sleeve doesn't answer"
        : running
          ? `Connected. ${plural(running, "drop")} running.`
          : "Connected. All quiet.";
  const sending = uploads.some((upload) => upload.state === "sending");

  return (
    <>
      <a
        href="#main"
        className="sr focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-50 focus:bg-ink focus:px-3 focus:py-1.5 focus:text-paper"
      >
        Skip to content
      </a>
      <div className="app">
        <aside className="rail">
          <Wordmark />
          <nav className="nav" aria-label="Pages">
            <Links />
          </nav>
          <div className="rail-foot">
            {last && (
              <div className="last" aria-live="polite">
                <span className="quiet">Last thing done</span>
                <b>{lastSentence(last)}</b>
                <span className="quiet">{when(last.created)}</span>{" "}
                {can && (
                  <button type="button" className="link" onClick={undo}>
                    Undo <kbd>Z</kbd>
                  </button>
                )}
                {problem && <span className="mt-1 block text-bad">{problem}</span>}
              </div>
            )}
            <div className={offline || (error && !state) ? "pulse off" : "pulse"}>
              <i />
              <span>{connection}</span>
            </div>
            <div className="rail-tools">
              <button type="button" className="link" onClick={() => setDark(toggleTheme() === "dark")}>
                {dark ? "Light" : "Dark"}
              </button>
              <button type="button" className="link keyhint" onClick={() => setKeys(true)}>
                Keys <kbd>?</kbd>
              </button>
            </div>
            {state?.user && (
              <div className="who">
                <span title={state.user}>{state.user}</span>
                <button
                  type="button"
                  className="link"
                  onClick={() => signOut().catch((cause: Error) => say(cause.message))}
                >
                  Sign out
                </button>
              </div>
            )}
          </div>
        </aside>
        <div className="min-w-0">
          {signedOut && (
            <div className="banner" role="status">
              <b>You're signed out.</b>
              <span>The work carries on on the NAS. Sign in again to see it.</span>
              <button type="button" className="link" onClick={() => window.location.reload()}>
                Sign in
              </button>
            </div>
          )}
          {offline && !signedOut && (
            <div className="banner" role="status">
              <b>Lost the connection to sleeve.</b>
              <span>
                The work carries on on the NAS; this page just can't see it.
                {sending ? " Uploads stop and pick up where they were when you drop the same files again." : ""} Trying
                again every few seconds.
              </span>
              <button type="button" className="link" onClick={reload}>
                Try now
              </button>
            </div>
          )}
          <main id="main" tabIndex={-1} ref={main}>
            {children}
          </main>
        </div>
      </div>
      {note && (
        <div className="did" role="status">
          <span>{note.text}</span>
          <span className="flex gap-4">
            {note.undo && can && (
              <button
                type="button"
                className="link"
                onClick={() => {
                  say(undefined);
                  undo();
                }}
              >
                Undo
              </button>
            )}
            <button type="button" className="link" onClick={() => say(undefined)}>
              OK
            </button>
          </span>
        </div>
      )}
      <nav className="tabbar" aria-label="Pages">
        <Links />
      </nav>
      {over && (
        <div className="dropping">
          <p className="t-page">Let go to drop</p>
        </div>
      )}
      <Keys open={keys} onClose={() => setKeys(false)} />
    </>
  );
}

export function Shell({ children }: { children: ReactNode }) {
  return (
    <LiveProvider>
      <PlayerProvider>
        <Frame>{children}</Frame>
      </PlayerProvider>
    </LiveProvider>
  );
}
