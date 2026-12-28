"use client";

import Link from "next/link";
import { useState } from "react";
import { Cover, Edge, Empty, Note, Skeleton } from "@/components/parts";
import { send } from "@/lib/client";
import { plural } from "@/lib/format";
import { useLive, useLoad } from "@/lib/live";
import type { Gap, Gaps } from "@/lib/types";

const missingOf = (gap: Gap) => (gap.marks ?? []).filter((there) => !there).length;
const name = (gap: Gap) => `${gap.album}${gap.year ? ` (${gap.year})` : ""}`;

/** The list as plain text, one album per paragraph. */
export function shoppingList(albums: Gap[]): string {
  return albums
    .map((gap) =>
      [
        `${gap.artist} - ${name(gap)}: ${missingOf(gap)} of ${gap.marks?.length ?? 0} missing`,
        ...(gap.missing ?? []).map((title) => `  ${title}`),
      ].join("\n"),
    )
    .join("\n\n");
}

function Row({ gap, onHide }: { gap: Gap; onHide: (gap: Gap) => void }) {
  const marks = gap.marks ?? [];
  const missing = missingOf(gap);
  const titles = gap.missing ?? [];
  const [all, setAll] = useState(false);
  return (
    <li className="gaprow">
      <Cover seed={`${gap.artist} - ${gap.album}`} src={`/api/cover?dir=${encodeURIComponent(gap.dir)}`} />
      <div>
        <span className="who-inline text-base">{gap.artist}</span>
        <br />
        {name(gap)}{" "}
        <span className="quiet">
          {missing} of {marks.length} missing
        </span>
        <br />
        <span
          className="slots"
          role="img"
          aria-label={`${marks.length - missing} of ${plural(marks.length, "track")} are there`}
        >
          {marks.map((there, index) => (
            // biome-ignore lint/suspicious/noArrayIndexKey: one mark per track, in track order.
            <i key={index} className={there ? undefined : "gap"} />
          ))}
        </span>
        <ol>
          {(all ? titles : titles.slice(0, 5)).map((title) => (
            <li key={title}>{title}</li>
          ))}
        </ol>
        {!all && titles.length > 5 && (
          <button type="button" className="link t-small" onClick={() => setAll(true)}>
            and {titles.length - 5} more. Show them
          </button>
        )}
      </div>
      <button type="button" className="link t-small" onClick={() => onHide(gap)}>
        {gap.hidden ? "Show this album again" : "Hide this album"}
      </button>
    </li>
  );
}

export function GapsView() {
  const { rev, reload, say } = useLive();
  const gaps = useLoad<Gaps>("/api/gaps", rev.gaps + rev.library);
  const [hidden, setHidden] = useState(false);
  const [problem, setProblem] = useState<string>();

  const albums = gaps.data?.albums ?? [];
  const withSongs = albums.filter((gap) => missingOf(gap) > 0);
  const open = withSongs.filter((gap) => !gap.hidden);
  const put = withSongs.filter((gap) => gap.hidden);
  const silent = albums.filter((gap) => missingOf(gap) === 0 && (gap.silent?.length ?? 0) > 0 && !gap.hidden);

  const hide = (gap: Gap) => {
    send("POST", "/api/gaps/hide", { release: gap.release, hidden: !gap.hidden }).then(
      () => {
        setProblem(undefined);
        gaps.reload();
        reload();
      },
      (cause: Error) => setProblem(cause.message),
    );
  };

  const copy = () => {
    navigator.clipboard.writeText(shoppingList(open)).then(
      () => say(`Copied the list of ${plural(open.length, "album")}.`),
      () => say("The browser didn't allow copying. Select the list and copy it by hand."),
    );
  };

  if (gaps.loading && !gaps.data) return <Skeleton label="Looking for gaps" />;
  const unchecked = gaps.data?.unchecked ?? 0;
  const uncheckedNote = unchecked > 0 && (
    <Note title={`sleeve couldn't check ${plural(unchecked, "album")}.`}>
      It didn't get {unchecked === 1 ? "its track list" : "their track lists"} from MusicBrainz, so{" "}
      {unchecked === 1 ? "it" : "they"} may have gaps that aren't listed here. sleeve asks again by itself.
    </Note>
  );

  if (gaps.data && !gaps.data.ready && !albums.length) {
    return (
      <Empty title="Still looking along the shelf">
        <p className="lede">
          sleeve compares every album with its track list at MusicBrainz, one request a second. If MusicBrainz doesn't
          answer, this waits and picks up again; the list fills in as it goes.
        </p>
        {uncheckedNote}
      </Empty>
    );
  }
  if (gaps.data && !open.length && !silent.length && !put.length) {
    return unchecked > 0 ? (
      <Empty title="No gaps found so far">
        <p className="lede">The albums sleeve could check have all their tracks.</p>
        {uncheckedNote}
      </Empty>
    ) : (
      <Empty title="No gaps">
        <p className="lede">Every album on your shelf has all its tracks.</p>
      </Empty>
    );
  }

  return (
    <>
      <div className="page-head">
        <h1 className="t-page">Albums with gaps</h1>
        <div className="row">
          <p className="lede">
            {open.length === 1 ? "1 album on your shelf is" : `${open.length} albums on your shelf are`} missing songs.
            Drop a missing track in any format and it fills the gap.
          </p>
          {open.length > 0 && (
            <button type="button" className="btn" onClick={copy}>
              Copy as a shopping list
            </button>
          )}
        </div>
        {gaps.data && !gaps.data.ready && (
          <p className="t-small quiet">sleeve is still looking along the shelf, so this list may grow.</p>
        )}
        {uncheckedNote}
      </div>
      {gaps.error && <Note kind="bad" title={gaps.error} />}
      {problem && <Note kind="bad" title={problem} />}

      {open.length > 0 && (
        <section>
          <div className="sec-head">
            <h2 className="t-head">Songs missing</h2>
          </div>
          <ul>
            {open.map((gap) => (
              <Row key={gap.release + gap.dir} gap={gap} onHide={hide} />
            ))}
          </ul>
        </section>
      )}

      {silent.length > 0 && (
        <section>
          <div className="sec-head">
            <h2 className="t-head">Discs sleeve can't fill</h2>
          </div>
          <p className="quiet max-w-[66ch] py-3">
            These releases include a disc that holds no audio to rip, such as a DVD. No songs are missing from their
            audio CDs, so they're listed once and left alone.
          </p>
          <ul>
            {silent.map((gap) => (
              <li key={gap.release + gap.dir} className="spine no-cover">
                <Edge seed={`${gap.artist} - ${gap.album}`} />
                <span className="min-w-0">
                  <span className="who">{gap.artist}</span>
                  <span className="what">{name(gap)}</span>
                </span>
                <span className="meta">{(gap.silent ?? []).join(", ")}</span>
              </li>
            ))}
          </ul>
        </section>
      )}

      {put.length > 0 && (
        <section>
          <p>
            <button type="button" className="link" onClick={() => setHidden(!hidden)}>
              {hidden
                ? "Don't show hidden albums"
                : `${plural(put.length, "hidden album")}. Show ${put.length === 1 ? "it" : "them"}`}
            </button>
          </p>
          {hidden && (
            <ul className="dim">
              {put.map((gap) => (
                <Row key={gap.release + gap.dir} gap={gap} onHide={hide} />
              ))}
            </ul>
          )}
        </section>
      )}
      <p className="t-small quiet pt-8">
        Is a file for one of these waiting?{" "}
        <Link className="link" href="/inbox">
          Look in the inbox
        </Link>
        .
      </p>
    </>
  );
}
