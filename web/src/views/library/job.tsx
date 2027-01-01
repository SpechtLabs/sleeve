"use client";

import { jobEnd } from "@/lib/library";
import type { Job } from "@/lib/types";

/** What sleeve does with many songs in the background, and how it went. */
export function JobNote({ job, ahead, onStop }: { job: Job; ahead: number; onStop: () => void }) {
  if (job.finished)
    return (
      <div className="said">
        {jobEnd(job)} {job.changed > 0 && "You can undo it in the history. "}
        <button type="button" className="link" onClick={onStop}>
          OK
        </button>
        {job.problem && <p className="t-small quiet">{job.problem}</p>}
      </div>
    );
  const at = Math.min(job.done + ahead, job.total).toLocaleString("en");
  return (
    <p className="said">
      {job.waiting
        ? `MusicBrainz doesn't answer, so sleeve tries again in a few minutes. ${at} of ${job.total.toLocaleString("en")} songs are done.`
        : `${job.kind === "details" ? "Writing and checking" : "Moving"} song ${at} of ${job.total.toLocaleString("en")}. You can close this page.`}{" "}
      {job.stopping ? (
        "It stops after the next few."
      ) : (
        <button type="button" className="link" onClick={onStop}>
          Stop
        </button>
      )}
    </p>
  );
}
