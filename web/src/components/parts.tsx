"use client";

import { Dialog as Base } from "@base-ui/react/dialog";
import Link from "next/link";
import { createContext, type ReactNode, useCallback, useContext, useEffect, useMemo, useRef, useState } from "react";
import type { Count } from "@/lib/count";
import { countSentence } from "@/lib/count";
import { drawing, palette } from "@/lib/cover";
import { plural } from "@/lib/format";
import type { StepName } from "@/lib/types";
import { cn } from "@/lib/utils";

// --- cover and spine ---------------------------------------------------------

function Drawn({ seed }: { seed: string }) {
  const { background, shapes } = useMemo(() => drawing(seed), [seed]);
  return (
    <svg viewBox="0 0 100 100" preserveAspectRatio="xMidYMid slice" aria-hidden="true">
      <rect width="100" height="100" fill={background} />
      {shapes.map((shape, index) => {
        const key = index;
        if (shape.kind === "circle")
          return <circle key={key} cx={shape.cx} cy={shape.cy} r={shape.r} fill={shape.fill} />;
        if (shape.kind === "polygon") return <polygon key={key} points={shape.points} fill={shape.fill} />;
        return (
          <rect
            key={key}
            x={shape.x}
            y={shape.y}
            width={shape.width}
            height={shape.height}
            fill={shape.fill}
            transform={shape.rotate === undefined ? undefined : `rotate(${shape.rotate} 50 50)`}
          />
        );
      })}
    </svg>
  );
}

/** The album's picture, or a drawn one when there's none. Decorative: the name always stands next to it. */
export function Cover({ src, seed, className }: { src?: string; seed: string; className?: string }) {
  const [failed, setFailed] = useState<string>();
  return (
    <span className={cn("cover", className)} aria-hidden="true">
      {src && failed !== src ? (
        // biome-ignore lint/performance/noImgElement: a static export has no image optimizer, and the picture comes from the API.
        <img src={src} alt="" loading="lazy" onError={() => setFailed(src)} />
      ) : (
        <Drawn seed={seed} />
      )}
    </span>
  );
}

/** The coloured edge of a spine. Set after loading, so no inline style is exported. */
export function Edge({ seed }: { seed: string }) {
  return <span className="edge" style={{ background: palette(seed)[0] }} />;
}

interface SpineProps {
  href?: string;
  seed: string;
  cover?: string;
  who: string;
  what: ReactNode;
  sub?: ReactNode;
  ask?: boolean;
  meta?: ReactNode;
  current?: boolean;
  struck?: boolean;
}

/** A row on the shelf: colour edge, cover, the artist in condensed bold, the title. */
export function Spine({ href, seed, cover, who, what, sub, ask, meta, current, struck }: SpineProps) {
  const inside = (
    <>
      <Edge seed={seed} />
      <Cover seed={seed} src={cover} />
      <span className="min-w-0">
        <span className="who">{who}</span>
        <span className="what">{what}</span>
        {sub && <span className={cn("what t-small", ask ? "ask" : "quiet")}>{sub}</span>}
      </span>
      {meta && <span className="meta">{meta}</span>}
    </>
  );
  const className = cn("spine", struck && "undone", !meta && "no-meta");
  return href ? (
    <Link href={href} className={className} aria-current={current ? "true" : undefined} scroll={false}>
      {inside}
    </Link>
  ) : (
    <div className={className}>{inside}</div>
  );
}

// --- the count -----------------------------------------------------------------

/** One bar that is the progress while sleeve works and the receipt afterwards. */
export function CountLine({ count }: { count: Count }) {
  if (!count.total) return null;
  return (
    <div className="count">
      <div className="bar" aria-hidden="true">
        {count.terms.map((term) => (
          <span key={term.key} className={`seg-${term.key}`} style={{ flexGrow: term.count }} />
        ))}
      </div>
      <p className="sum">
        <span className="sr">{countSentence(count)}</span>
        <span className="total" aria-hidden="true">
          {plural(count.total, "file")}
        </span>
        {count.terms.map((term, index) => (
          <span key={term.key} className="contents" aria-hidden="true">
            <span className="op">{index ? "+" : "="}</span>
            <span className="term">
              <i className={`seg-${term.key}`} />
              {term.href ? (
                <Link href={term.href}>
                  {term.count.toLocaleString("en")} {term.label}
                </Link>
              ) : (
                `${term.count.toLocaleString("en")} ${term.label}`
              )}
            </span>
          </span>
        ))}
      </p>
    </div>
  );
}

const stepNames: { key: StepName; label: string }[] = [
  { key: "receive", label: "Receive" },
  { key: "check", label: "Check" },
  { key: "identify", label: "Identify" },
  { key: "shelve", label: "Shelve" },
];

export function Steps({ now }: { now: StepName }) {
  const current = stepNames.findIndex((step) => step.key === now);
  return (
    <ol className="steps" aria-label={`Step ${current + 1} of 4: ${stepNames[current]?.label}`}>
      {stepNames.map((step, index) => (
        <li key={step.key} className={index < current ? "done" : index === current ? "now" : undefined}>
          {step.label}
        </li>
      ))}
    </ol>
  );
}

// --- small things ------------------------------------------------------------

export function Note({
  kind,
  title,
  children,
  actions,
}: {
  kind?: "bad" | "ask";
  title?: string;
  children?: ReactNode;
  actions?: ReactNode;
}) {
  return (
    <div className={cn("note", kind)} role={kind === "bad" ? "alert" : undefined}>
      <div>
        {title && <b>{title}</b>}
        {children}
        {actions && <span className="mt-2.5 flex flex-wrap gap-3">{actions}</span>}
      </div>
    </div>
  );
}

/** Grey bars that only appear when the answer takes a while. */
export function Skeleton({ label = "Loading" }: { label?: string }) {
  return (
    <div className="skeleton" role="status">
      <span className="sr">{label}</span>
      <i />
      <i />
      <i />
      <i />
    </div>
  );
}

export function Empty({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <div className="page-head">
      <h1 className="t-page">{title}</h1>
      {children}
    </div>
  );
}

export const tick = (
  <svg viewBox="0 0 14 14" aria-hidden="true">
    <path d="M2 7.5 5.5 11 12 3.5" fill="none" stroke="currentColor" strokeWidth="2.2" />
  </svg>
);

// --- listening ---------------------------------------------------------------

interface Player {
  playing?: string;
  toggle: (src: string) => void;
}

const PlayerContext = createContext<Player>({ toggle: () => {} });

/** Plays twenty seconds from a third into the song, which says more than its first bars. */
export function PlayerProvider({ children }: { children: ReactNode }) {
  const audio = useRef<HTMLAudioElement | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  const [playing, setPlaying] = useState<string>();

  const stop = useCallback(() => {
    clearTimeout(timer.current);
    audio.current?.pause();
    setPlaying(undefined);
  }, []);

  const toggle = useCallback(
    (src: string) => {
      if (playing === src) return stop();
      stop();
      const element = audio.current ?? new Audio();
      audio.current = element;
      element.src = src;
      element.onloadedmetadata = () => {
        if (Number.isFinite(element.duration) && element.duration > 60) element.currentTime = element.duration / 3;
      };
      element.onended = stop;
      element.onerror = stop;
      element.play().then(
        () => {
          setPlaying(src);
          timer.current = setTimeout(stop, 20_000);
        },
        () => stop(),
      );
    },
    [playing, stop],
  );

  useEffect(() => stop, [stop]);
  const value = useMemo(() => ({ playing, toggle }), [playing, toggle]);
  return <PlayerContext.Provider value={value}>{children}</PlayerContext.Provider>;
}

export function PlayButton({ src, what }: { src: string; what: string }) {
  const { playing, toggle } = useContext(PlayerContext);
  const on = playing === src;
  return (
    <button
      type="button"
      className="play"
      data-play
      aria-pressed={on}
      title={on ? "Stop" : "Play 20 seconds"}
      aria-label={`${on ? "Stop" : "Play 20 seconds of"} ${what}`}
      onClick={() => toggle(src)}
    >
      <svg viewBox="0 0 10 10" aria-hidden="true">
        {on ? (
          <rect x="2" y="2" width="6" height="6" fill="currentColor" />
        ) : (
          <path d="M2 1v8l7-4z" fill="currentColor" />
        )}
      </svg>
    </button>
  );
}

// --- dialog ------------------------------------------------------------------

interface ModalProps {
  open: boolean;
  onClose: () => void;
  title: string;
  /** An alert asks before something that can't be taken back. */
  alert?: boolean;
  children: ReactNode;
}

export function Modal({ open, onClose, title, alert, children }: ModalProps) {
  return (
    <Base.Root open={open} onOpenChange={(next) => !next && onClose()}>
      <Base.Portal>
        <Base.Backdrop className="dialog-back" />
        <Base.Popup className="dialog dialog-pop" {...(alert ? { role: "alertdialog" } : {})}>
          <Base.Title className="t-head">{title}</Base.Title>
          {children}
        </Base.Popup>
      </Base.Portal>
    </Base.Root>
  );
}

/** A checkbox for a group, half ticked when only some of it is. */
export function Half({
  all,
  some,
  label,
  onChange,
}: {
  all: boolean;
  some: boolean;
  label: string;
  onChange: () => void;
}) {
  const box = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (box.current) box.current.indeterminate = some && !all;
  }, [some, all]);
  return <input ref={box} type="checkbox" className="check" aria-label={label} checked={all} onChange={onChange} />;
}
