"use client";

import Link from "next/link";
import { type ReactNode, type RefObject, useId, useMemo, useState } from "react";
import { Cover, Modal, Note, PlayButton } from "@/components/parts";
import { answerAll, type Progress } from "@/lib/answers";
import { send } from "@/lib/client";
import { baseName, clock, codecName, inWords, plural, quality, when } from "@/lib/format";
import { splitTitle } from "@/lib/history";
import {
  type Case,
  candidateFacts,
  fileTitle,
  fitSentence,
  headingOf,
  headings,
  type Kind,
  kindOf,
  leftOut,
  matrix,
  ruleSentence,
} from "@/lib/inbox";
import { useLive, useLoad } from "@/lib/live";
import type { Answer, AskedFile, Candidate, Compared, Drop, Question } from "@/lib/types";

/** What the keyboard can do in the open case. */
export interface CaseKeys {
  primary?: () => void;
  link?: () => void;
  tags?: () => void;
  discard?: () => void;
  book?: () => void;
  pick?: (index: number) => void;
}

export interface CaseProps {
  item: Case;
  questions: Question[];
  drop?: Drop;
  keys: RefObject<CaseKeys>;
  /** Called when the case is settled, with the words for "last thing done". */
  onDone: (said: string) => void;
}

const filesOf = (question: Question): AskedFile[] => question.body.files ?? [];
const candidatesOf = (question: Question): Candidate[] => question.body.candidates ?? [];
const audio = (file: AskedFile) => `/api/audio?file=${file.id}`;
const coverOf = (question: Question) =>
  filesOf(question)[0] ? `/api/cover?file=${filesOf(question)[0].id}` : undefined;

function candidateName(candidate: Candidate): string {
  return candidate.disambiguation ? `${candidate.title} (${candidate.disambiguation})` : candidate.title;
}

/** Sends one answer and reports how it went. */
function useAnswer(onDone: (said: string) => void) {
  const [problem, setProblem] = useState<string>();
  const [busy, setBusy] = useState(false);
  const answer = (question: Question, body: Answer, said: string) => {
    setBusy(true);
    send("POST", `/api/inbox/${question.id}/answer`, body).then(
      () => {
        setBusy(false);
        setProblem(undefined);
        onDone(said);
      },
      (cause: Error) => {
        setBusy(false);
        setProblem(cause.message);
      },
    );
  };
  return { answer, problem, busy };
}

function Head({
  question,
  heading,
  children,
  facts,
}: {
  question: Question;
  heading: string;
  children: ReactNode;
  facts: ReactNode[];
}) {
  return (
    <div className="case-head">
      <Cover seed={question.title} src={coverOf(question)} />
      <div>
        <h1 className="t-page">{heading}</h1>
        <p className="lede mt-2">{children}</p>
        <p className="facts">
          {facts.filter(Boolean).map((fact, index) => (
            // biome-ignore lint/suspicious/noArrayIndexKey: a fixed list of facts.
            <span key={index}>{fact}</span>
          ))}
        </p>
      </div>
    </div>
  );
}

function commonFacts(question: Question, drop?: Drop): ReactNode[] {
  const files = filesOf(question);
  const formats = [...new Set(files.map((file) => quality({ codec: file.codec, bits: file.bits, rate: file.rate })))];
  return [
    files.length === 1
      ? baseName(files[0].path)
      : `${plural(files.length, "file")}, ${formats.slice(0, 2).join(" and ")}`,
    files.length === 1 ? `${quality(files[0])}, ${clock(files[0].duration)}` : "",
    drop ? `From “${drop.name}”, ${when(drop.created)}` : `Waiting since ${when(question.created)}`,
  ];
}

function Decide({
  primary,
  children,
  busy,
  problem,
}: {
  primary: ReactNode;
  children?: ReactNode;
  busy: boolean;
  problem?: string;
}) {
  return (
    <>
      {problem && (
        <Note kind="bad" title="That didn't work.">
          {problem}
        </Note>
      )}
      <div className="decide" aria-busy={busy}>
        {primary}
        <div className="rest">{children}</div>
      </div>
    </>
  );
}

/** Says before the decision that AcoustID hears about it. */
function Sharing() {
  const { state } = useLive();
  if (!state?.shares) return null;
  return (
    <p className="t-small quiet">
      If AcoustID doesn't know the sound yet, sleeve tells it tomorrow what this is. Undo it before then and nothing is
      sent.
    </p>
  );
}

// --- audiobooks --------------------------------------------------------------

/** The answer "it's an audiobook", if there's a folder for them. */
function useBook(question: Question, answer: (question: Question, body: Answer, said: string) => void) {
  const { state } = useLive();
  const move = state?.books
    ? () => answer(question, { action: "book" }, `Moved ${question.title} to your audiobooks`)
    : undefined;
  return { move, likely: Boolean(move && question.body.book) };
}

function BookButton({ busy, onClick }: { busy: boolean; onClick?: () => void }) {
  return (
    <button type="button" className="btn primary" disabled={busy} onClick={onClick}>
      Move to my audiobooks <kbd>↵</kbd>
    </button>
  );
}

function BookNote({ question }: { question: Question }) {
  if (!question.body.book) return null;
  return (
    <Note title={`${question.body.book}.`}>
      As an audiobook, the files keep their names and tags and stay out of the music.
    </Note>
  );
}

// --- the link dialog ---------------------------------------------------------

interface LinkProps {
  question: Question;
  open: boolean;
  onClose: () => void;
  /** A release goes back to the case, which shows it track by track. */
  onRelease?: (candidate: Candidate) => void;
  onAnswer: (body: Answer, said: string) => void;
}

function LinkDialog({ question, open, onClose, onRelease, onAnswer }: LinkProps) {
  const [link, setLink] = useState("");
  const [found, setFound] = useState<Compared>();
  const [problem, setProblem] = useState<string>();
  const [busy, setBusy] = useState(false);
  const field = useId();

  const compare = () => {
    if (!/musicbrainz\.org\/(release|recording)\/[0-9a-f-]{36}/i.test(link) && !/^[0-9a-f-]{36}$/i.test(link.trim())) {
      setProblem("That isn't a MusicBrainz release or recording link.");
      return;
    }
    setBusy(true);
    send<Compared>("POST", `/api/inbox/${question.id}/compare`, { link: link.trim() }).then(
      (answer) => {
        setBusy(false);
        setProblem(undefined);
        if (answer?.release && onRelease) {
          onRelease(answer.release);
          onClose();
        } else setFound(answer);
      },
      (cause: Error) => {
        setBusy(false);
        setProblem(cause.message);
      },
    );
  };

  const release = found?.release;
  const recording = found?.recording;
  return (
    <Modal open={open} onClose={onClose} title="Paste a MusicBrainz link">
      <p>
        A link to the release, or to the recording for a single. sleeve then shows how your files fit it before anything
        is filed.
      </p>
      <form
        className="grid gap-3"
        onSubmit={(event) => {
          event.preventDefault();
          compare();
        }}
      >
        <label className="sr" htmlFor={field}>
          MusicBrainz link
        </label>
        <input
          id={field}
          className="field"
          placeholder="https://musicbrainz.org/release/…"
          value={link}
          onChange={(event) => {
            setLink(event.target.value);
            setFound(undefined);
          }}
        />
        {problem && <p className="text-bad">{problem}</p>}
        {release && (
          <Note title={`${release.artist}, ${candidateName(release)}`}>
            {candidateFacts(release)}. {fitSentence(release)}
          </Note>
        )}
        {recording && (
          <Note title={`${recording.artist}, ${recording.title}`}>
            Would go to <span className="path">{recording.goes}</span>.{" "}
            {Math.abs(recording.off) > 3
              ? `Its length is ${Math.round(Math.abs(recording.off))} s off from your file.`
              : "The length agrees with your file."}
          </Note>
        )}
        {(release || recording) && <Sharing />}
        <div className="row">
          <button type="button" className="btn" onClick={onClose}>
            Cancel
          </button>
          {release ? (
            <button
              type="button"
              className="btn primary"
              onClick={() =>
                onAnswer(
                  { action: "release", release: release.release },
                  `Filed ${question.title} as ${candidateName(release)}`,
                )
              }
            >
              File as {candidateName(release)}
            </button>
          ) : recording ? (
            <button
              type="button"
              className="btn primary"
              onClick={() =>
                onAnswer(
                  { action: "recording", recording: recording.id },
                  `Filed ${recording.title} by ${recording.artist}`,
                )
              }
            >
              File as this recording
            </button>
          ) : (
            <button type="submit" className="btn primary" disabled={busy || !link.trim()}>
              Compare with my files
            </button>
          )}
        </div>
      </form>
    </Modal>
  );
}

// --- which edition, what album, damaged ---------------------------------------

function AlbumTags({
  question,
  onSubmit,
  busy,
}: {
  question: Question;
  onSubmit: (artist: string, album: string, year: string) => void;
  busy: boolean;
}) {
  const { suggestion } = question.body;
  const [artist, setArtist] = useState(suggestion.artist ?? "");
  const [album, setAlbum] = useState(suggestion.album ?? "");
  const [year, setYear] = useState(suggestion.year ?? "");
  return (
    <form
      className="rulebox"
      onSubmit={(event) => {
        event.preventDefault();
        onSubmit(artist.trim(), album.trim(), year.trim());
      }}
    >
      <p>
        <b>Keep the tags the files carry.</b> sleeve files them as one album under these names, without a MusicBrainz
        entry and without a list of gaps.
      </p>
      <dl className="kv items-center">
        <dt>Album artist</dt>
        <dd>
          <input
            className="field"
            value={artist}
            onChange={(event) => setArtist(event.target.value)}
            aria-label="Album artist"
          />
        </dd>
        <dt>Album</dt>
        <dd>
          <input
            className="field"
            value={album}
            onChange={(event) => setAlbum(event.target.value)}
            aria-label="Album"
          />
        </dd>
        <dt>Year</dt>
        <dd>
          <input
            className="field max-w-[8ch]"
            value={year}
            onChange={(event) => setYear(event.target.value)}
            aria-label="Year"
            inputMode="numeric"
          />
        </dd>
      </dl>
      <div>
        <button type="submit" className="btn" disabled={busy || !artist.trim() || !album.trim()}>
          File with these tags
        </button>
      </div>
    </form>
  );
}

export function EditionCase({ item, drop, keys, onDone }: CaseProps) {
  const question = item.questions[0];
  const kind = kindOf(question);
  const { answer, problem, busy } = useAnswer(onDone);
  const [extra, setExtra] = useState<Candidate>();
  const [picked, setPicked] = useState(0);
  const [linking, setLinking] = useState(false);
  const [tagging, setTagging] = useState(kind === "album" && !question.body.book);
  const [unfolded, setUnfolded] = useState<number[]>([]);
  const group = useId();

  const candidates = useMemo(() => {
    const list = candidatesOf(question);
    return extra
      ? [...list.filter((candidate) => candidate.release !== extra.release).slice(0, 2), extra]
      : list.slice(0, 3);
  }, [question, extra]);
  const files = useMemo(
    () =>
      [...filesOf(question)]
        .sort(
          (a, b) =>
            (a.tags.disc ?? 0) - (b.tags.disc ?? 0) ||
            (a.tags.track ?? 0) - (b.tags.track ?? 0) ||
            a.path.localeCompare(b.path),
        )
        .map((file) => ({ path: file.path, title: fileTitle(file), duration: file.duration, id: file.id })),
    [question],
  );
  const lines = useMemo(() => matrix(files, candidates), [files, candidates]);
  const chosen = candidates[Math.min(picked, candidates.length - 1)];
  const position = new Map(files.map((file, index) => [file.path, index + 1]));

  const file = () =>
    chosen &&
    answer(
      question,
      { action: "release", release: chosen.release },
      `Filed ${question.title} as ${candidateName(chosen)}`,
    );
  const discard = () => answer(question, { action: "discard" }, `Moved ${question.title} to the attic`);
  const book = useBook(question, answer);
  keys.current = {
    primary: book.likely ? book.move : chosen ? file : undefined,
    link: () => setLinking(true),
    tags: () => setTagging(true),
    discard,
    book: book.move,
    pick: (index) => index < candidates.length && setPicked(index),
  };

  const count = files.length;
  const { who, what } = splitTitle(question.title);
  const named = who ? `${what} by ${who}` : what;
  const lede =
    kind === "damaged"
      ? (filesOf(question).find((item) => item.error)?.error ?? "A file in this drop doesn't decode cleanly.")
      : candidates.length > 1
        ? `Your ${plural(count, "file")} fit ${inWords(candidates.length)} editions of ${named}. The audio can't tell them apart, so this one is yours to call.`
        : candidates.length === 1
          ? `sleeve found one release for ${named}, but it doesn't fit well enough to file it without you.`
          : `MusicBrainz has no release that fits these ${plural(count, "file")}.${book.likely ? "" : " Keep the tags they carry, or paste a link to the right release."}`;

  const row = (
    line: { label: string; seconds?: number; file?: string; cells: { same: boolean; text: string; note?: string }[] },
    key: string,
  ) => (
    <tr key={key}>
      <td className={line.file ? "file" : "quiet"}>
        {line.file && <span className="quiet num">{String(position.get(line.file) ?? 0).padStart(2, "0")}</span>}
        {line.file && "\u2002"}
        {line.label}
        {line.seconds ? <span className="len num">{clock(line.seconds)}</span> : null}
      </td>
      {line.cells.map((cell, index) => (
        // biome-ignore lint/suspicious/noArrayIndexKey: one cell per candidate, in their order.
        <td key={index} className={`c ${cell.same ? "" : "diff"} ${index === picked ? "picked" : ""}`}>
          {cell.same ? line.file ? <span className="same">same</span> : null : cell.text}
          {cell.note && <span className="t-small block">{cell.note}</span>}
        </td>
      ))}
    </tr>
  );

  return (
    <>
      <Head question={question} heading={headingOf(question)} facts={commonFacts(question, drop)}>
        {lede}
      </Head>
      <BookNote question={question} />

      {candidates.length > 0 && (
        <>
          <fieldset className="cand-list">
            <legend className="sr">Candidates</legend>
            {candidates.map((candidate, index) => (
              <label key={candidate.release}>
                <input
                  type="radio"
                  name={`${group}-list`}
                  checked={index === picked}
                  onChange={() => setPicked(index)}
                />
                <b>{candidateName(candidate)}</b>
                <span>
                  {candidateFacts(candidate)}. {fitSentence(candidate)}
                </span>
              </label>
            ))}
          </fieldset>
          <div className="matrix-wrap">
            <table className="matrix">
              <thead>
                <tr>
                  <th scope="col" className="align-bottom pb-2.5">
                    Your files
                  </th>
                  {candidates.map((candidate, index) => (
                    <th key={candidate.release} scope="col" className={`cand ${index === picked ? "picked" : ""}`}>
                      <label>
                        <input
                          type="radio"
                          name={`${group}-head`}
                          checked={index === picked}
                          onChange={() => setPicked(index)}
                        />
                        <b>{candidateName(candidate)}</b>
                        <span>{candidateFacts(candidate)}</span>
                        <span>{fitSentence(candidate)}</span>
                        {candidate.layout && (
                          <span className="font-semibold text-ink">The disc layout matches exactly.</span>
                        )}
                        {candidate === extra && <span>From the link you pasted.</span>}
                      </label>
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {lines.map((line, index) => {
                  if ("row" in line) return row(line.row, line.row.file ?? "missing");
                  if (unfolded.includes(index)) return line.fold.map((item) => row(item, item.file ?? item.label));
                  return (
                    <tr key={line.sentence} className="fold">
                      <td colSpan={candidates.length + 1}>
                        <button type="button" className="link" onClick={() => setUnfolded([...unfolded, index])}>
                          {line.sentence} Show them
                        </button>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </>
      )}

      {tagging && (
        <AlbumTags
          question={question}
          busy={busy}
          onSubmit={(artist, album, year) =>
            answer(question, { action: "tags", artist, album, year }, `Kept the tags of ${album}`)
          }
        />
      )}

      {chosen && kind !== "damaged" && <Sharing />}
      <Decide
        busy={busy}
        problem={problem}
        primary={
          <>
            {book.likely && <BookButton busy={busy} onClick={book.move} />}
            {chosen && (
              <button type="button" className={book.likely ? "btn" : "btn primary"} disabled={busy} onClick={file}>
                {kind === "damaged" ? "Keep it in" : "File as"} {candidateName(chosen)} {!book.likely && <kbd>↵</kbd>}
              </button>
            )}
          </>
        }
      >
        <button type="button" className="link" onClick={() => setLinking(true)}>
          Paste a MusicBrainz link <kbd>L</kbd>
        </button>
        {!tagging && (
          <button type="button" className="link" onClick={() => setTagging(true)}>
            Keep my tags <kbd>T</kbd>
          </button>
        )}
        {book.move && !book.likely && (
          <button type="button" className="link" disabled={busy} onClick={book.move}>
            Move to my audiobooks <kbd>B</kbd>
          </button>
        )}
        <button type="button" className="link" disabled={busy} onClick={discard}>
          Move to the attic <kbd>X</kbd>
        </button>
      </Decide>
      <p className="t-small quiet">
        Whatever you choose can be undone from History. Filing tags the album and lists any gap; it deletes nothing.
      </p>

      <LinkDialog
        question={question}
        open={linking}
        onClose={() => setLinking(false)}
        onRelease={(candidate) => {
          setExtra(candidate);
          setPicked(Math.min(candidatesOf(question).filter((item) => item.release !== candidate.release).length, 2));
        }}
        onAnswer={(body, said) => answer(question, body, said)}
      />
    </>
  );
}

// --- one song ----------------------------------------------------------------

const singleReasons: Partial<Record<Question["why"], string>> = {
  unknown: "The fingerprint service doesn't know this recording, so there's nothing to check the tags against.",
  "no-reliable":
    "The fingerprint points to a recording, but artist, title or length don't agree with it. That's typical for a cover.",
  clip: "The song with this name is much longer, so this may be a teaser. Discard it, or file it if you want to keep it.",
  "no-candidate": "MusicBrainz has no recording that fits this file.",
  "odd-track": "This file doesn't fit the release that the rest of its folder belongs to.",
  "second-file": "The album already has a file for this track, and this one isn't the same audio.",
  restored: "You put this back from the attic, and sleeve doesn't know where it belongs.",
};

function extension(path: string): string {
  const at = path.lastIndexOf(".");
  return at > 0 ? path.slice(at) : "";
}

export function SingleCase({ item, drop, keys, onDone }: CaseProps) {
  const question = item.questions[0];
  const kind: Kind = kindOf(question);
  const file = filesOf(question)[0];
  const { suggestion, existing } = question.body;
  const hits = (question.body.hits ?? []).slice(0, 3);
  const { answer, problem, busy } = useAnswer(onDone);
  const [artist, setArtist] = useState(suggestion.artist ?? "");
  const [title, setTitle] = useState(suggestion.title ?? "");
  const [hit, setHit] = useState("");
  const [rule, setRule] = useState(Boolean(suggestion.pattern));
  const [linking, setLinking] = useState(false);
  const group = useId();
  const preview = useLoad<string[] | null>(
    suggestion.pattern ? `/api/rules/preview?pattern=${encodeURIComponent(suggestion.pattern)}` : null,
  );
  const others = Math.max(0, (preview.data?.length ?? 0) - 1);

  const chosenHit = hits.find((item) => item.id === hit);
  const usesRule = rule && Boolean(suggestion.pattern) && !chosenHit;
  const fileIt = () => {
    if (chosenHit)
      return answer(
        question,
        { action: "recording", recording: chosenHit.id },
        `Filed ${chosenHit.title} by ${(chosenHit.artists ?? []).join(", ")}`,
      );
    if (!artist.trim() || !title.trim()) return;
    answer(
      question,
      {
        action: "tags",
        artist: artist.trim(),
        title: title.trim(),
        pattern: usesRule ? suggestion.pattern : undefined,
      },
      `Filed ${title.trim()} by ${artist.trim()}${usesRule ? " and saved the rule" : ""}`,
    );
  };
  const bonus = () => answer(question, { action: "bonus" }, `Added ${question.title} to the album`);
  const discard = () => answer(question, { action: "discard" }, `Moved ${question.title} to the attic`);
  const book = useBook(question, answer);
  const canBonus = kind === "belongs" && Boolean(existing);
  keys.current = {
    primary: book.likely ? book.move : canBonus ? bonus : fileIt,
    link: () => setLinking(true),
    tags: fileIt,
    discard,
    book: book.move,
  };

  if (!file) return <Note kind="bad" title="This question has no file any more." />;
  const reason = kind === "failed" ? (file.error ?? "Writing the tags failed.") : (singleReasons[question.why] ?? "");

  return (
    <>
      <Head question={question} heading={headingOf(question)} facts={commonFacts(question, drop)}>
        {reason}
      </Head>
      <BookNote question={question} />

      <div className="pair">
        <div className="copy">
          <h2 className="t-sub flex items-center gap-2.5">
            <PlayButton src={audio(file)} what="your file" />
            Your file
          </h2>
          <dl className="kv">
            <dt>Artist tag</dt>
            <dd className={file.tags.artist !== artist ? "diffv" : undefined}>
              {file.tags.artist || <span className="quiet">empty</span>}
            </dd>
            <dt>Title tag</dt>
            <dd className={file.tags.title !== title ? "diffv" : undefined}>
              {file.tags.title || <span className="quiet">empty</span>}
            </dd>
            {file.tags.album && (
              <>
                <dt>Album tag</dt>
                <dd>{file.tags.album}</dd>
              </>
            )}
            <dt>Length</dt>
            <dd className="num">{clock(file.duration)}</dd>
          </dl>
          {file.flags?.includes("wrong-length") && (
            <p className="why">
              The file's header claims another length. sleeve goes by the audio and corrects the header.
            </p>
          )}
          {kind !== "failed" && file.error && <p className="why text-bad">{file.error}</p>}
        </div>

        <div className="copy">
          <h2 className="t-sub">{chosenHit ? "The recording you picked" : "sleeve's suggestion"}</h2>
          <dl className="kv items-center">
            <dt>Artist</dt>
            <dd>
              <input
                className="field"
                value={chosenHit ? (chosenHit.artists ?? []).join(", ") : artist}
                disabled={Boolean(chosenHit)}
                onChange={(event) => setArtist(event.target.value)}
                aria-label="Artist"
              />
            </dd>
            <dt>Title</dt>
            <dd>
              <input
                className="field"
                value={chosenHit ? chosenHit.title : title}
                disabled={Boolean(chosenHit)}
                onChange={(event) => setTitle(event.target.value)}
                aria-label="Title"
              />
            </dd>
            {!chosenHit && artist.trim() && title.trim() && (
              <>
                <dt>Goes to</dt>
                <dd className="path">
                  {artist.trim()}/Singles/{title.trim()}
                  {extension(file.path)}
                </dd>
              </>
            )}
          </dl>
          {suggestion.pattern && !chosenHit && (
            <p className="why">In a cover's file name the performer is the artist.</p>
          )}
        </div>
      </div>

      {hits.length > 0 && (
        <fieldset className="hits max-w-[72ch]">
          <legend className="t-sub pb-1">What the fingerprint is closest to</legend>
          <label>
            <input type="radio" name={group} checked={!hit} onChange={() => setHit("")} />
            <b>None of these.</b>
            <span className="t-small quiet">File it under the artist and title above.</span>
          </label>
          {hits.map((item) => {
            const off = Math.round(item.duration - file.duration);
            return (
              <label key={item.id}>
                <input type="radio" name={group} checked={hit === item.id} onChange={() => setHit(item.id)} />
                <b>
                  {(item.artists ?? []).join(", ")}, {item.title}
                </b>
                <span className="t-small quiet num">
                  {clock(item.duration)}
                  {Math.abs(off) > 3
                    ? `, ${Math.abs(off)} s ${off > 0 ? "longer" : "shorter"} than your file`
                    : ", the length agrees"}
                </span>
              </label>
            );
          })}
        </fieldset>
      )}

      {suggestion.pattern && !chosenHit && (
        <div className="rulebox">
          <label className="flex items-start gap-2.5">
            <input
              type="checkbox"
              className="check mt-0.5"
              checked={rule}
              onChange={(event) => setRule(event.target.checked)}
            />
            <span>
              <b>Do this for every file like it.</b>{" "}
              {ruleSentence(suggestion.pattern, artist.trim() || "the one above")}
            </span>
          </label>
          <p className="t-small quiet">
            {others > 0
              ? `${plural(others, "more file")} waiting in the inbox ${others === 1 ? "matches" : "match"} this rule and would go through now. `
              : ""}
            A rule never overrides a fingerprint that says otherwise. You can delete rules under{" "}
            <Link className="link" href="/inbox/rules">
              Rules
            </Link>
            .
          </p>
        </div>
      )}

      {canBonus && existing && (
        <Note title="The album is on your shelf.">
          <span className="path">{existing.dir}</span>, {plural(existing.tracks?.length ?? 0, "track")}. As a bonus
          track this song goes behind its last track.
        </Note>
      )}
      {chosenHit && !canBonus && <Sharing />}

      <Decide
        busy={busy}
        problem={problem}
        primary={
          book.likely ? (
            <>
              <BookButton busy={busy} onClick={book.move} />
              <button
                type="button"
                className="btn"
                disabled={busy || (!chosenHit && (!artist.trim() || !title.trim()))}
                onClick={fileIt}
              >
                {chosenHit ? "File as this recording" : "File as a single"}
              </button>
            </>
          ) : canBonus ? (
            <button type="button" className="btn primary" disabled={busy} onClick={bonus}>
              Add it to the album as a bonus track <kbd>↵</kbd>
            </button>
          ) : (
            <button
              type="button"
              className="btn primary"
              disabled={busy || (!chosenHit && (!artist.trim() || !title.trim()))}
              onClick={fileIt}
            >
              {chosenHit
                ? "File as this recording"
                : usesRule
                  ? "File as a single and save the rule"
                  : "File as a single"}{" "}
              <kbd>↵</kbd>
            </button>
          )
        }
      >
        {canBonus && (
          <button type="button" className="link" disabled={busy || !artist.trim() || !title.trim()} onClick={fileIt}>
            File as a single instead <kbd>T</kbd>
          </button>
        )}
        <button type="button" className="link" onClick={() => setLinking(true)}>
          Paste a MusicBrainz link <kbd>L</kbd>
        </button>
        {book.move && !book.likely && (
          <button type="button" className="link" disabled={busy} onClick={book.move}>
            Move to my audiobooks <kbd>B</kbd>
          </button>
        )}
        <button type="button" className="link" disabled={busy} onClick={discard}>
          Move to the attic <kbd>X</kbd>
        </button>
      </Decide>

      <LinkDialog
        question={question}
        open={linking}
        onClose={() => setLinking(false)}
        onAnswer={(body, said) => answer(question, body, said)}
      />
    </>
  );
}

// --- many at once ------------------------------------------------------------

export function GroupCase({ item, questions, drop, keys, onDone }: CaseProps) {
  const [off, setOff] = useState<number[]>([]);
  const [progress, setProgress] = useState<Progress>();
  const [problem, setProblem] = useState<string>();
  const [all, setAll] = useState(false);
  const rest = leftOut(item, questions);
  const chosen = item.questions.filter((question) => !off.includes(question.id));
  const busy = Boolean(progress);

  const run = async (list: Question[], body: (question: Question) => Answer, said: string) => {
    setProblem(undefined);
    const went = await answerAll(list, body, setProgress);
    if (went) setProblem(went);
    else onDone(said);
  };
  const accept = () =>
    chosen.length &&
    run(
      chosen,
      ({ body }) => ({ action: "tags", artist: body.suggestion.artist, title: body.suggestion.title }),
      `Accepted ${plural(chosen.length, "suggestion")}${drop ? ` from ${drop.name}` : ""}`,
    );
  const discard = () =>
    run(item.questions, () => ({ action: "discard" }), `Moved ${plural(item.questions.length, "file")} to the attic`);
  keys.current = { primary: accept, discard };

  const shown = all ? item.questions : item.questions.slice(0, 12);
  const toggle = (id: number) =>
    setOff((now) => (now.includes(id) ? now.filter((other) => other !== id) : [...now, id]));

  return (
    <>
      <Head
        question={item.questions[0]}
        heading={`Accept these ${item.questions.length} together?`}
        facts={[
          drop ? `From “${drop.name}”, ${when(drop.created)}` : "",
          drop?.count?.shelved ? `${plural(drop.count.shelved, "other file")} went through on their own` : "",
        ]}
      >
        sleeve wasn't sure about these files, but it has a suggestion for each and says why. Untick what looks wrong and
        decide those one by one.
      </Head>

      <div className="matrix-wrap">
        <table className="bulk">
          <thead>
            <tr>
              <th>
                <input
                  type="checkbox"
                  className="check"
                  checked={off.length === 0}
                  onChange={() => setOff(off.length ? [] : item.questions.map((question) => question.id))}
                  aria-label={`Select all ${item.questions.length} suggestions`}
                />
              </th>
              <th scope="col">File</th>
              <th scope="col">Suggestion</th>
              <th scope="col">Why sleeve asks</th>
            </tr>
          </thead>
          <tbody>
            {shown.map((question) => {
              const file = filesOf(question)[0];
              const { artist, title } = question.body.suggestion;
              return (
                <tr key={question.id}>
                  <td>
                    <input
                      type="checkbox"
                      className="check"
                      checked={!off.includes(question.id)}
                      onChange={() => toggle(question.id)}
                      aria-label={`Accept the suggestion for ${question.title}`}
                    />
                  </td>
                  <td>
                    <span className="flex items-center gap-2.5">
                      {file && <PlayButton src={audio(file)} what={question.title} />}
                      <span className="min-w-0">
                        <span className="from text-ink">{file ? baseName(file.path) : question.title}</span>
                        {file && (
                          <span className="from num">
                            {codecName(file.codec)}, {clock(file.duration)}
                          </span>
                        )}
                      </span>
                    </span>
                  </td>
                  <td>
                    <b className="who-inline">{artist}</b>
                    <br />
                    {title}
                    <span className="t-small block">
                      <Link className="link" href={`/inbox?case=${question.id}`}>
                        Decide this one alone
                      </Link>
                    </span>
                  </td>
                  <td className="why">{singleReasons[question.why]}</td>
                </tr>
              );
            })}
            {!all && item.questions.length > shown.length && (
              <tr className="fold">
                <td colSpan={4}>
                  <button type="button" className="link" onClick={() => setAll(true)}>
                    {item.questions.length - shown.length} more files. Show them
                  </button>
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>

      <Decide
        busy={busy}
        problem={problem}
        primary={
          <button type="button" className="btn primary" disabled={busy || !chosen.length} onClick={accept}>
            {progress
              ? `Filing ${progress.done + 1} of ${progress.total}…`
              : `Accept ${plural(chosen.length, "suggestion")}`}{" "}
            <kbd>↵</kbd>
          </button>
        }
      >
        {rest.length > 0 && (
          <span className="t-small quiet">
            {plural(rest.length, "more file")} of this drop {rest.length === 1 ? "has" : "have"} no suggestion and{" "}
            {rest.length === 1 ? "stays" : "stay"} in the inbox.
          </span>
        )}
        <button type="button" className="link" disabled={busy} onClick={discard}>
          Move all {item.questions.length} to the attic <kbd>X</kbd>
        </button>
      </Decide>
    </>
  );
}

// --- which copy --------------------------------------------------------------

function summarize(tracks: { codec: string; bits?: number; rate: number; bitrate: number; duration: number }[]) {
  const formats = [
    ...new Set(
      tracks.map((track) =>
        quality(
          track.bits
            ? { codec: track.codec, bits: track.bits, rate: track.rate }
            : { codec: track.codec, bitrate: Math.round(track.bitrate / 16) * 16 },
        ),
      ),
    ),
  ];
  return {
    format: formats.join(" and "),
    tracks: tracks.length,
    length: clock(tracks.reduce((sum, track) => sum + track.duration, 0)),
  };
}

export function ReplaceCase({ item, drop, keys, onDone }: CaseProps) {
  const question = item.questions[0];
  const { answer, problem, busy } = useAnswer(onDone);
  const files = filesOf(question);
  const old = summarize(question.body.existing?.tracks ?? []);
  const fresh = summarize(files);
  const lowpass = files.some((file) => file.flags?.some((flag) => flag.startsWith("lowpass")));
  const faults = files.filter((file) => file.error).length;

  const keep = () => answer(question, { action: "discard" }, `Kept your copy of ${question.title}`);
  const replace = () => answer(question, { action: "replace" }, `Replaced your copy of ${question.title}`);
  const both = () => answer(question, { action: "keep-both" }, `Kept both copies of ${question.title}`);
  keys.current = { primary: keep, discard: keep };
  const differs = (a: string | number, b: string | number) => (a !== b ? "diffv" : undefined);

  return (
    <>
      <Head
        question={question}
        heading={headings.replace}
        facts={[question.title, drop ? `From “${drop.name}”, ${when(drop.created)}` : ""]}
      >
        You have this album already, and sleeve's rules can't say which copy is better.
        {lowpass
          ? " The new copy is lossless on paper, but its treble stops the way an MP3's does. It may be an MP3 that someone converted."
          : ""}
      </Head>

      <div className="pair">
        <div className="copy">
          <h2 className="t-sub">On your shelf</h2>
          <dl className="kv">
            <dt>Format</dt>
            <dd>{old.format || "unknown"}</dd>
            <dt>Tracks</dt>
            <dd className="num">{old.tracks}</dd>
            <dt>Length</dt>
            <dd className="num">{old.length}</dd>
            <dt>Folder</dt>
            <dd className="path">{question.body.existing?.dir}</dd>
          </dl>
        </div>
        <div className="copy">
          <h2 className="t-sub flex items-center gap-2.5">
            {files[0] && <PlayButton src={audio(files[0])} what="the new copy" />}
            New copy
          </h2>
          <dl className="kv">
            <dt>Format</dt>
            <dd className={differs(old.format, fresh.format)}>{fresh.format}</dd>
            <dt>Tracks</dt>
            <dd className={`num ${differs(old.tracks, fresh.tracks) ?? ""}`}>{fresh.tracks}</dd>
            <dt>Length</dt>
            <dd className={`num ${differs(old.length, fresh.length) ?? ""}`}>{fresh.length}</dd>
            {(lowpass || faults > 0) && (
              <>
                <dt>Noticed</dt>
                <dd className="diffv">
                  {[
                    lowpass ? "treble cut off like an MP3" : "",
                    faults ? `${plural(faults, "file")} with decoder faults` : "",
                  ]
                    .filter(Boolean)
                    .join("; ")}
                </dd>
              </>
            )}
          </dl>
        </div>
      </div>
      {lowpass && (
        <p className="why max-w-[68ch]">
          A real CD rip carries sound up to about 20 kHz. If this copy came from an MP3, it's larger than yours and no
          better.
        </p>
      )}

      <Decide
        busy={busy}
        problem={problem}
        primary={
          <button type="button" className="btn primary" disabled={busy} onClick={keep}>
            Keep mine, new copy to the attic <kbd>↵</kbd>
          </button>
        }
      >
        <button type="button" className="link" disabled={busy} onClick={replace}>
          Replace with the new copy
        </button>
        <button type="button" className="link" disabled={busy} onClick={both}>
          Keep both as separate editions
        </button>
      </Decide>
      <p className="t-small quiet">Whichever copy loses goes to the attic and stays there until you delete it.</p>
    </>
  );
}

/** The layout a case gets. Give it the case's key, so that a new case starts fresh. */
export function CaseView(props: CaseProps) {
  if (props.item.group) return <GroupCase {...props} />;
  switch (kindOf(props.item.questions[0])) {
    case "edition":
    case "album":
    case "damaged":
      return <EditionCase {...props} />;
    case "replace":
      return <ReplaceCase {...props} />;
    default:
      return <SingleCase {...props} />;
  }
}
