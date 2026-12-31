import { send } from "./client";
import type { Answer, Question } from "./types";

export interface Progress {
  done: number;
  total: number;
}

/**
 * Answers questions one after the other, as the API asks. It stops at the first
 * one that fails and returns a sentence about it, or nothing if all went through.
 */
export async function answerAll(
  list: Question[],
  body: (question: Question) => Answer,
  onProgress: (progress: Progress | undefined) => void,
): Promise<string | undefined> {
  let done = 0;
  for (const question of list) {
    onProgress({ done, total: list.length });
    try {
      await send("POST", `/api/inbox/${question.id}/answer`, body(question));
    } catch (cause) {
      onProgress(undefined);
      return `${done} of ${list.length} went through, then “${question.title}” stopped it: ${cause instanceof Error ? cause.message : "no answer"}`;
    }
    done += 1;
  }
  onProgress(undefined);
  return undefined;
}
